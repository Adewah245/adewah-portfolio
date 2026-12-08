package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"adewah-portfolio/backend/model"
	"golang.org/x/crypto/bcrypt"
)

const (
	adminSessionCookie = "portfolio_admin_session"
	adminCSRFCookie    = "portfolio_admin_csrf"
	adminSessionTTL    = 12 * time.Hour
	maxAdminBodyBytes  = 8 * 1024
)

type adminContextKey struct{}

func (api *API) AdminSession(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		session, ok := adminSessionFromContext(r.Context())
		csrfCookie, err := r.Cookie(adminCSRFCookie)
		if !ok || err != nil || !validCSRF(csrfCookie.Value, session.CSRFHash) {
			WriteError(w, http.StatusUnauthorized, "admin_auth_required", "Administrator sign-in is required.")
			return
		}
		writeJSON(w, api.logger, http.StatusOK, map[string]string{
			"email": session.Email,
			"role":  session.Role,
			"csrf":  csrfCookie.Value,
		})
	case http.MethodPost:
		api.createAdminSession(w, r)
	case http.MethodDelete:
		api.deleteAdminSession(w, r)
	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET, POST, or DELETE for this endpoint.")
	}
}

func (api *API) createAdminSession(w http.ResponseWriter, r *http.Request) {
	if !api.allowedOrigin(r) {
		WriteError(w, http.StatusForbidden, "origin_not_allowed", "This origin is not allowed.")
		return
	}
	if api.admin == nil {
		WriteError(w, http.StatusServiceUnavailable, "admin_unavailable", "Administrator sign-in is unavailable.")
		return
	}
	var credentials struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeStrictJSON(w, r, maxAdminBodyBytes, &credentials); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_request", "Send a valid administrator sign-in request.")
		return
	}
	credentials.Email = strings.TrimSpace(strings.ToLower(credentials.Email))
	if _, err := mail.ParseAddress(credentials.Email); err != nil || !model.ValidAdminPassword(credentials.Password) {
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	account, err := api.admin.AdminByEmail(ctx, credentials.Email)
	if errors.Is(err, model.ErrNotFound) {
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
		return
	}
	if err != nil {
		api.logger.Error("load administrator account", "error", err)
		WriteError(w, http.StatusInternalServerError, "admin_unavailable", "Administrator sign-in is unavailable.")
		return
	}
	if bcrypt.CompareHashAndPassword(account.PasswordHash, []byte(credentials.Password)) != nil {
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect.")
		return
	}

	sessionToken, err := randomToken(32)
	if err != nil {
		api.logger.Error("generate administrator session", "error", err)
		WriteError(w, http.StatusInternalServerError, "admin_session_failed", "Sign-in could not be completed.")
		return
	}
	csrfToken, err := randomToken(32)
	if err != nil {
		api.logger.Error("generate administrator CSRF token", "error", err)
		WriteError(w, http.StatusInternalServerError, "admin_session_failed", "Sign-in could not be completed.")
		return
	}
	expiresAt := time.Now().UTC().Add(adminSessionTTL)
	if err := api.admin.CreateAdminSession(ctx, hashToken(sessionToken), hashToken(csrfToken), account.ID, expiresAt); err != nil {
		api.logger.Error("create administrator session", "error", err)
		WriteError(w, http.StatusInternalServerError, "admin_session_failed", "Sign-in could not be completed.")
		return
	}
	if err := api.admin.WriteAuditLog(ctx, account.ID, "admin.login", "admin", account.ID, nil); err != nil {
		api.logger.Error("audit administrator login", "error", err)
		if deleteErr := api.admin.DeleteAdminSession(ctx, hashToken(sessionToken)); deleteErr != nil {
			api.logger.Error("remove unaudited administrator session", "error", deleteErr)
		}
		WriteError(w, http.StatusInternalServerError, "admin_session_failed", "Sign-in could not be completed.")
		return
	}
	api.setAdminCookies(w, sessionToken, csrfToken, expiresAt)
	writeJSON(w, api.logger, http.StatusOK, map[string]string{
		"email": account.Email,
		"role":  "admin",
		"csrf":  csrfToken,
	})
}

func (api *API) deleteAdminSession(w http.ResponseWriter, r *http.Request) {
	if !api.allowedOrigin(r) {
		WriteError(w, http.StatusForbidden, "origin_not_allowed", "This origin is not allowed.")
		return
	}
	session, ok := adminSessionFromContext(r.Context())
	if !ok || !api.validateCSRFRequest(r, session) {
		WriteError(w, http.StatusForbidden, "csrf_invalid", "The administrator request could not be verified.")
		return
	}
	tokenCookie, _ := r.Cookie(adminSessionCookie)
	if tokenCookie != nil && api.admin != nil {
		if err := api.admin.WriteAuditLog(r.Context(), session.ID, "admin.logout", "admin", session.ID, nil); err != nil {
			api.logger.Error("audit administrator logout", "error", err)
			WriteError(w, http.StatusInternalServerError, "admin_session_failed", "Sign-out could not be completed.")
			return
		}
		if err := api.admin.DeleteAdminSession(r.Context(), hashToken(tokenCookie.Value)); err != nil {
			api.logger.Error("delete administrator session", "error", err)
			WriteError(w, http.StatusInternalServerError, "admin_session_failed", "Sign-out could not be completed.")
			return
		}
	}
	api.clearAdminCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (api *API) RequireAdmin(next http.Handler, csrfRequired bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if api.admin == nil {
			WriteError(w, http.StatusServiceUnavailable, "admin_unavailable", "Administrator services are unavailable.")
			return
		}
		tokenCookie, err := r.Cookie(adminSessionCookie)
		if err != nil || tokenCookie.Value == "" {
			WriteError(w, http.StatusUnauthorized, "admin_auth_required", "Administrator sign-in is required.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		session, err := api.admin.FindAdminSession(ctx, hashToken(tokenCookie.Value))
		if errors.Is(err, model.ErrNotFound) {
			api.clearAdminCookies(w)
			WriteError(w, http.StatusUnauthorized, "admin_auth_required", "Administrator sign-in is required.")
			return
		}
		if err != nil {
			api.logger.Error("validate administrator session", "error", err)
			WriteError(w, http.StatusInternalServerError, "admin_unavailable", "Administrator services are unavailable.")
			return
		}
		if csrfRequired && (!api.allowedOrigin(r) || !api.validateCSRFRequest(r, session)) {
			WriteError(w, http.StatusForbidden, "csrf_invalid", "The administrator request could not be verified.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), adminContextKey{}, session)))
	})
}

func (api *API) ProjectReportingAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if api.credentials == nil {
			WriteError(w, http.StatusServiceUnavailable, "reporting_unavailable", "Project reporting is unavailable.")
			return
		}
		keyID, secret, ok := parseProjectCredential(r.Header.Get("Authorization"))
		if !ok {
			WriteError(w, http.StatusUnauthorized, "project_auth_required", "A valid project reporting credential is required.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		projectID, err := api.credentials.AuthenticateProjectCredential(ctx, keyID, hashToken(secret))
		if errors.Is(err, model.ErrInvalidProjectCredential) {
			WriteError(w, http.StatusUnauthorized, "project_auth_required", "A valid project reporting credential is required.")
			return
		}
		if err != nil {
			api.logger.Error("authenticate project reporting credential", "error", err)
			WriteError(w, http.StatusInternalServerError, "reporting_unavailable", "Project reporting is unavailable.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), projectIDContextKey{}, projectID)))
	})
}

type projectIDContextKey struct{}

func ReportingProjectID(ctx context.Context) string {
	projectID, _ := ctx.Value(projectIDContextKey{}).(string)
	return projectID
}

func adminSessionFromContext(ctx context.Context) (model.AdminSession, bool) {
	session, ok := ctx.Value(adminContextKey{}).(model.AdminSession)
	return session, ok
}

func (api *API) validateCSRFRequest(r *http.Request, session model.AdminSession) bool {
	cookie, err := r.Cookie(adminCSRFCookie)
	if err != nil {
		return false
	}
	header := r.Header.Get("X-CSRF-Token")
	return header != "" &&
		subtle.ConstantTimeCompare([]byte(header), []byte(cookie.Value)) == 1 &&
		validCSRF(cookie.Value, session.CSRFHash)
}

func validCSRF(value string, expectedHash []byte) bool {
	if value == "" || len(expectedHash) != sha256.Size {
		return false
	}
	return subtle.ConstantTimeCompare(hashToken(value), expectedHash) == 1
}

func (api *API) allowedOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	for _, allowed := range api.allowedOrigins {
		if origin == allowed {
			return true
		}
	}
	return false
}

func (api *API) setAdminCookies(w http.ResponseWriter, sessionToken, csrfToken string, expiresAt time.Time) {
	maxAge := int(time.Until(expiresAt).Seconds())
	http.SetCookie(w, &http.Cookie{
		Name: adminSessionCookie, Value: sessionToken, Path: "/", Expires: expiresAt,
		MaxAge: maxAge, HttpOnly: true, Secure: api.cookieSecure, SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: adminCSRFCookie, Value: csrfToken, Path: "/", Expires: expiresAt,
		MaxAge: maxAge, Secure: api.cookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

func (api *API) clearAdminCookies(w http.ResponseWriter) {
	for _, name := range []string{adminSessionCookie, adminCSRFCookie} {
		http.SetCookie(w, &http.Cookie{
			Name: name, Value: "", Path: "/", MaxAge: -1,
			HttpOnly: name == adminSessionCookie, Secure: api.cookieSecure, SameSite: http.SameSiteStrictMode,
		})
	}
}

func parseProjectCredential(value string) (string, string, bool) {
	if !strings.HasPrefix(value, "Bearer ") {
		return "", "", false
	}
	credential := strings.TrimPrefix(value, "Bearer ")
	keyID, secret, ok := strings.Cut(credential, ".")
	if !ok || keyID == "" || len(keyID) > 64 || len(secret) < 40 || len(secret) > 128 {
		return "", "", false
	}
	return keyID, secret, true
}

func randomToken(size int) (string, error) {
	token := make([]byte, size)
	if _, err := io.ReadFull(rand.Reader, token); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(token), nil
}

func hashToken(value string) []byte {
	hash := sha256.Sum256([]byte(value))
	return hash[:]
}
