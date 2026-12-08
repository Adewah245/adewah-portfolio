package handlers

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"adewah-portfolio/backend/model"
)

const (
	analyticsConsentCookie = "portfolio_analytics_consent"
	analyticsVisitorCookie = "portfolio_analytics_visitor"
	analyticsSessionCookie = "portfolio_analytics_session"
	analyticsCookieTTL     = 180 * 24 * time.Hour
	maxAnalyticsBodyBytes  = 8 * 1024
)

var (
	idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,128}$`)
	pseudonymPattern      = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
)

func (api *API) AnalyticsConsent(w http.ResponseWriter, r *http.Request) {
	if !api.analyticsAvailable() {
		WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "Privacy-conscious analytics are not configured.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		consent, err := r.Cookie(analyticsConsentCookie)
		decision := err == nil && (consent.Value == "granted" || consent.Value == "denied")
		writeJSON(w, api.logger, http.StatusOK, map[string]bool{
			"consented": err == nil && consent.Value == "granted",
			"decided":   decision,
		})
	case http.MethodPost:
		api.grantAnalyticsConsent(w, r)
	case http.MethodDelete:
		api.revokeAnalyticsConsent(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET, POST, or DELETE for this endpoint.")
	}
}

func (api *API) analyticsSameSite() http.SameSite {
	if api.cookieSecure {
		return http.SameSiteNoneMode
	}
	return http.SameSiteLaxMode
}

func (api *API) grantAnalyticsConsent(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Granted *bool `json:"granted"`
	}
	if err := decodeStrictJSON(w, r, 1024, &request); err != nil || request.Granted == nil {
		writeDecodeError(w, err, "invalid_consent", "Send an explicit analytics consent decision.")
		return
	}
	if !*request.Granted {
		visitorCookie, err := r.Cookie(analyticsVisitorCookie)
		if err == nil && visitorCookie.Value != "" && api.analytics != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			if err := api.analytics.RevokeVisitorConsent(ctx, api.anonymousHash(visitorCookie.Value)); err != nil {
				cancel()
				api.logger.Error("remove analytics after consent denial", "error", err)
				WriteError(w, http.StatusInternalServerError, "consent_revocation_failed", "Analytics consent could not be updated.")
				return
			}
			cancel()
		}
		api.clearAnalyticsCookies(w)
		http.SetCookie(w, &http.Cookie{
			Name: analyticsConsentCookie, Value: "denied", Path: "/", MaxAge: int(analyticsCookieTTL.Seconds()),
			Expires: time.Now().Add(analyticsCookieTTL), HttpOnly: true, Secure: api.cookieSecure,
			SameSite: api.analyticsSameSite(),
		})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	visitorCookie, err := r.Cookie(analyticsVisitorCookie)
	if err != nil || visitorCookie.Value == "" {
		token, err := randomToken(32)
		if err != nil {
			api.logger.Error("create anonymous analytics identifier", "error", err)
			WriteError(w, http.StatusInternalServerError, "consent_failed", "Analytics consent could not be saved.")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: analyticsVisitorCookie, Value: token, Path: "/", MaxAge: int(analyticsCookieTTL.Seconds()),
			Expires: time.Now().Add(analyticsCookieTTL), HttpOnly: true, Secure: api.cookieSecure,
			SameSite: api.analyticsSameSite(),
		})
	}
	sessionCookie, err := r.Cookie(analyticsSessionCookie)
	if err != nil || sessionCookie.Value == "" {
		token, err := randomToken(32)
		if err != nil {
			api.logger.Error("create anonymous analytics session", "error", err)
			WriteError(w, http.StatusInternalServerError, "consent_failed", "Analytics consent could not be saved.")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: analyticsSessionCookie, Value: token, Path: "/", HttpOnly: true, Secure: api.cookieSecure,
			SameSite: api.analyticsSameSite(),
		})
	}
	http.SetCookie(w, &http.Cookie{
		Name: analyticsConsentCookie, Value: "granted", Path: "/", MaxAge: int(analyticsCookieTTL.Seconds()),
		Expires: time.Now().Add(analyticsCookieTTL), HttpOnly: true, Secure: api.cookieSecure,
		SameSite: api.analyticsSameSite(),
	})
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) revokeAnalyticsConsent(w http.ResponseWriter, r *http.Request) {
	visitorCookie, err := r.Cookie(analyticsVisitorCookie)
	if err == nil && visitorCookie.Value != "" && api.analytics != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := api.analytics.RevokeVisitorConsent(ctx, api.anonymousHash(visitorCookie.Value)); err != nil {
			api.logger.Error("revoke analytics consent", "error", err)
			WriteError(w, http.StatusInternalServerError, "consent_revocation_failed", "Analytics consent could not be revoked.")
			return
		}
	}
	api.clearAnalyticsCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) RecordVisitor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST for this endpoint.")
		return
	}
	var request struct {
		EventID  string `json:"eventId"`
		Path     string `json:"path"`
		Referrer string `json:"referrer"`
	}
	if err := decodeStrictJSON(w, r, maxAnalyticsBodyBytes, &request); err != nil {
		writeDecodeError(w, err, "invalid_analytics_event", "Send one valid page-view event.")
		return
	}
	if !idempotencyKeyPattern.MatchString(request.EventID) || !validPortfolioPath(request.Path) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_analytics_event", "The page-view event is invalid.")
		return
	}
	visitorHash, sessionHash, ok := api.consentedVisitor(r)
	if !ok {
		WriteError(w, http.StatusForbidden, "analytics_consent_required", "Accept analytics tracking before sending visitor events.")
		return
	}
	event := model.VisitorEvent{
		IdempotencyKey:  request.EventID,
		EventType:       "portfolio_page_view",
		VisitorHash:     visitorHash,
		SessionHash:     sessionHash,
		Path:            request.Path,
		ReferrerHost:    referrerHost(request.Referrer),
		DeviceCategory:  deviceCategory(r.UserAgent()),
		BrowserCategory: browserCategory(r.UserAgent()),
	}
	api.saveVisitorEvent(w, r, event)
}

func (api *API) RecordProjectVisit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST for this endpoint.")
		return
	}
	var request struct {
		EventID   string `json:"eventId"`
		ProjectID string `json:"projectId"`
		EventType string `json:"eventType"`
		Path      string `json:"path"`
		Referrer  string `json:"referrer"`
	}
	if err := decodeStrictJSON(w, r, maxAnalyticsBodyBytes, &request); err != nil {
		writeDecodeError(w, err, "invalid_analytics_event", "Send one valid project event.")
		return
	}
	if !idempotencyKeyPattern.MatchString(request.EventID) ||
		!projectIDRegexp.MatchString(request.ProjectID) ||
		(request.EventType != "project_card_view" && request.EventType != "project_outbound_click") ||
		!validPortfolioPath(request.Path) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_analytics_event", "The project event is invalid.")
		return
	}
	visitorHash, _, ok := api.consentedVisitor(r)
	if !ok {
		WriteError(w, http.StatusForbidden, "analytics_consent_required", "Accept analytics tracking before sending visitor events.")
		return
	}
	api.saveVisitorEvent(w, r, model.VisitorEvent{
		IdempotencyKey:  request.EventID,
		EventType:       request.EventType,
		ProjectID:       request.ProjectID,
		VisitorHash:     visitorHash,
		Path:            request.Path,
		ReferrerHost:    referrerHost(request.Referrer),
		DeviceCategory:  deviceCategory(r.UserAgent()),
		BrowserCategory: browserCategory(r.UserAgent()),
	})
}

func (api *API) RecordRegistration(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST for this endpoint.")
		return
	}
	var request struct {
		EventID           string `json:"eventId"`
		UserRef           string `json:"userRef"`
		SharedIdentityRef string `json:"sharedIdentityRef"`
		IdentityConsent   bool   `json:"identityConsent"`
	}
	if api.analytics == nil {
		WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "Verified user analytics are unavailable.")
		return
	}
	if err := decodeStrictJSON(w, r, maxAnalyticsBodyBytes, &request); err != nil {
		writeDecodeError(w, err, "invalid_registration_event", "Send one valid registration event.")
		return
	}
	if !idempotencyKeyPattern.MatchString(request.EventID) || !pseudonymPattern.MatchString(request.UserRef) ||
		(request.IdentityConsent && !pseudonymPattern.MatchString(request.SharedIdentityRef)) ||
		(!request.IdentityConsent && request.SharedIdentityRef != "") {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_registration_event", "The registration event is invalid.")
		return
	}
	registration := model.ProjectRegistration{
		ProjectID:         ReportingProjectID(r.Context()),
		UserRefHash:       api.pseudonymHash(request.UserRef),
		IdempotencyKey:    request.EventID,
		IdentityConsented: request.IdentityConsent,
	}
	if request.IdentityConsent {
		registration.IdentityRefHash = api.pseudonymHash(request.SharedIdentityRef)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	inserted, err := api.analytics.RecordRegistration(ctx, registration)
	if err != nil {
		api.logger.Error("record verified registration event", "error", err)
		WriteError(w, http.StatusInternalServerError, "registration_event_failed", "The registration event could not be recorded.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	if err := writeJSONBody(w, map[string]any{"accepted": true, "firstRegistration": inserted}); err != nil {
		api.logger.Error("write registration event response", "error", err)
	}
}

func (api *API) RecordActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST for this endpoint.")
		return
	}
	var request struct {
		EventID   string `json:"eventId"`
		UserRef   string `json:"userRef"`
		EventType string `json:"eventType"`
	}
	if api.analytics == nil {
		WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "Verified user analytics are unavailable.")
		return
	}
	if err := decodeStrictJSON(w, r, maxAnalyticsBodyBytes, &request); err != nil {
		writeDecodeError(w, err, "invalid_activity_event", "Send one valid qualifying activity event.")
		return
	}
	if !idempotencyKeyPattern.MatchString(request.EventID) ||
		!pseudonymPattern.MatchString(request.UserRef) ||
		!qualifyingActivity(request.EventType) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_activity_event", "The qualifying activity event is invalid.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	inserted, err := api.analytics.RecordActivity(ctx, model.ProjectActivity{
		ProjectID:      ReportingProjectID(r.Context()),
		UserRefHash:    api.pseudonymHash(request.UserRef),
		EventType:      request.EventType,
		IdempotencyKey: request.EventID,
	})
	if err != nil {
		api.logger.Error("record verified activity event", "error", err)
		WriteError(w, http.StatusInternalServerError, "activity_event_failed", "The activity event could not be recorded.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	if err := writeJSONBody(w, map[string]bool{"accepted": true, "recorded": inserted}); err != nil {
		api.logger.Error("write activity event response", "error", err)
	}
}

func (api *API) RecordApplicationVisit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST for this endpoint.")
		return
	}
	var request struct {
		EventID    string `json:"eventId"`
		VisitorRef string `json:"visitorRef"`
	}
	if api.analytics == nil {
		WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "Application visit analytics are unavailable.")
		return
	}
	if err := decodeStrictJSON(w, r, maxAnalyticsBodyBytes, &request); err != nil {
		writeDecodeError(w, err, "invalid_application_visit", "Send one valid application-visit event.")
		return
	}
	if !idempotencyKeyPattern.MatchString(request.EventID) || !pseudonymPattern.MatchString(request.VisitorRef) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_application_visit", "The application-visit event is invalid.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	inserted, err := api.analytics.RecordVisitorEvent(ctx, model.VisitorEvent{
		IdempotencyKey:  request.EventID,
		EventType:       "application_visit",
		ProjectID:       ReportingProjectID(r.Context()),
		ProjectUserHash: api.pseudonymHash(request.VisitorRef),
	})
	if err != nil {
		api.logger.Error("record authenticated application visit", "error", err)
		WriteError(w, http.StatusInternalServerError, "application_visit_failed", "The application visit could not be recorded.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	if err := writeJSONBody(w, map[string]bool{"accepted": true, "recorded": inserted}); err != nil {
		api.logger.Error("write application visit response", "error", err)
	}
}

func (api *API) RecordIdentityLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST for this endpoint.")
		return
	}
	if api.analytics == nil {
		WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "Identity linking is unavailable.")
		return
	}
	var request struct {
		UserRef           string `json:"userRef"`
		SharedIdentityRef string `json:"sharedIdentityRef"`
		IdentityConsent   *bool  `json:"identityConsent"`
	}
	if err := decodeStrictJSON(w, r, maxAnalyticsBodyBytes, &request); err != nil {
		writeDecodeError(w, err, "invalid_identity_link", "Send one valid identity-consent update.")
		return
	}
	if !pseudonymPattern.MatchString(request.UserRef) || request.IdentityConsent == nil ||
		(*request.IdentityConsent && !pseudonymPattern.MatchString(request.SharedIdentityRef)) ||
		(!*request.IdentityConsent && request.SharedIdentityRef != "") {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_identity_link", "The identity-consent update is invalid.")
		return
	}
	identityHash := ""
	if *request.IdentityConsent {
		identityHash = api.pseudonymHash(request.SharedIdentityRef)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	err := api.analytics.SetIdentityLink(
		ctx,
		ReportingProjectID(r.Context()),
		api.pseudonymHash(request.UserRef),
		identityHash,
		*request.IdentityConsent,
	)
	if errors.Is(err, model.ErrNotFound) {
		WriteError(w, http.StatusNotFound, "registered_account_not_found", "The registered account could not be matched.")
		return
	}
	if err != nil {
		api.logger.Error("update cross-project identity consent", "error", err)
		WriteError(w, http.StatusInternalServerError, "identity_link_failed", "The identity-consent update could not be saved.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) saveVisitorEvent(w http.ResponseWriter, r *http.Request, event model.VisitorEvent) {
	if api.analytics == nil {
		WriteError(w, http.StatusServiceUnavailable, "analytics_unavailable", "Visitor analytics are unavailable.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	inserted, err := api.analytics.RecordVisitorEvent(ctx, event)
	if errors.Is(err, model.ErrNotFound) || errors.Is(err, model.ErrTrackingDisabled) {
		WriteError(w, http.StatusNotFound, "project_tracking_unavailable", "Project tracking is not available.")
		return
	}
	if err != nil {
		api.logger.Error("record visitor analytics event", "error", err)
		WriteError(w, http.StatusInternalServerError, "analytics_event_failed", "The analytics event could not be recorded.")
		return
	}
	w.WriteHeader(http.StatusAccepted)
	if err := writeJSONBody(w, map[string]bool{"accepted": true, "recorded": inserted}); err != nil {
		api.logger.Error("write visitor analytics response", "error", err)
	}
}

func (api *API) analyticsAvailable() bool {
	return api.analytics != nil && len(api.analyticsKey) >= 32
}

func (api *API) consentedVisitor(r *http.Request) (string, string, bool) {
	consent, consentErr := r.Cookie(analyticsConsentCookie)
	visitor, visitorErr := r.Cookie(analyticsVisitorCookie)
	session, sessionErr := r.Cookie(analyticsSessionCookie)
	if consentErr != nil || visitorErr != nil || sessionErr != nil ||
		consent.Value != "granted" || visitor.Value == "" || session.Value == "" || !api.analyticsAvailable() {
		return "", "", false
	}
	return api.anonymousHash(visitor.Value), api.anonymousHash(session.Value), true
}

func (api *API) anonymousHash(value string) string {
	mac := hmac.New(sha256.New, api.analyticsKey)
	_, _ = mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func (api *API) pseudonymHash(value string) string {
	return api.anonymousHash(value)
}

func (api *API) clearAnalyticsCookies(w http.ResponseWriter) {
	for _, name := range []string{analyticsConsentCookie, analyticsVisitorCookie, analyticsSessionCookie} {
		http.SetCookie(w, &http.Cookie{
			Name: name, Value: "", Path: "/", MaxAge: -1,
			HttpOnly: true, Secure: api.cookieSecure, SameSite: api.analyticsSameSite(),
		})
	}
}

func validPortfolioPath(path string) bool {
	return path != "" && strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") &&
		!strings.ContainsAny(path, "?#") && utf8.RuneCountInString(path) <= 512
}

func referrerHost(value string) string {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if len(host) > 255 {
		return ""
	}
	return host
}

func deviceCategory(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "ipad"), strings.Contains(ua, "tablet"):
		return "tablet"
	case strings.Contains(ua, "mobile"), strings.Contains(ua, "iphone"), strings.Contains(ua, "android"):
		return "mobile"
	default:
		return "desktop"
	}
}

func browserCategory(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "edg/"):
		return "edge"
	case strings.Contains(ua, "firefox/"):
		return "firefox"
	case strings.Contains(ua, "chrome/") || strings.Contains(ua, "crios/"):
		return "chrome"
	case strings.Contains(ua, "safari/"):
		return "safari"
	default:
		return "other"
	}
}

func qualifyingActivity(eventType string) bool {
	switch eventType {
	case "task_completed", "conversation_completed", "content_created", "meaningful_action":
		return true
	default:
		return false
	}
}

func writeJSONBody(w http.ResponseWriter, value any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	return json.NewEncoder(w).Encode(value)
}
