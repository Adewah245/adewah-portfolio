package router

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"adewah-portfolio/backend/config"
	"adewah-portfolio/backend/handlers"
	"adewah-portfolio/backend/middleware"
)

func New(cfg config.Config, api *handlers.API) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/health", http.HandlerFunc(api.Health))
	mux.Handle("/api/projects", http.HandlerFunc(api.ListProjects))
	mux.Handle("/api/projects/", http.HandlerFunc(api.GetProject))
	mux.Handle("/api/contact", middleware.RateLimit(10, time.Minute)(http.HandlerFunc(api.CreateContact)))
	mux.Handle("/api/analytics/consent", middleware.RateLimit(20, time.Minute)(http.HandlerFunc(api.AnalyticsConsent)))
	mux.Handle("/api/analytics/visitor", middleware.RateLimitBy(120, time.Minute, analyticsRateKey)(http.HandlerFunc(api.RecordVisitor)))
	mux.Handle("/api/analytics/project-visit", middleware.RateLimitBy(120, time.Minute, analyticsRateKey)(http.HandlerFunc(api.RecordProjectVisit)))
	mux.Handle("/api/analytics/events/registration", api.ProjectReportingAuth(middleware.RateLimitBy(1200, time.Minute, projectRateKey)(http.HandlerFunc(api.RecordRegistration))))
	mux.Handle("/api/analytics/events/activity", api.ProjectReportingAuth(middleware.RateLimitBy(1200, time.Minute, projectRateKey)(http.HandlerFunc(api.RecordActivity))))
	mux.Handle("/api/analytics/events/visit", api.ProjectReportingAuth(middleware.RateLimitBy(1200, time.Minute, projectRateKey)(http.HandlerFunc(api.RecordApplicationVisit))))
	mux.Handle("/api/analytics/events/identity-link", api.ProjectReportingAuth(middleware.RateLimitBy(1200, time.Minute, projectRateKey)(http.HandlerFunc(api.RecordIdentityLink))))
	mux.Handle("/api/admin/session", adminSessionHandler(api))
	mux.Handle("/api/admin/analytics/overview", api.RequireAdmin(http.HandlerFunc(api.AdminAnalyticsOverview), false))
	mux.Handle("/api/admin/analytics/visitors", api.RequireAdmin(http.HandlerFunc(api.AdminAnalyticsVisitors), false))
	mux.Handle("/api/admin/analytics/projects", api.RequireAdmin(http.HandlerFunc(api.AdminAnalyticsProjects), false))
	mux.Handle("/api/admin/analytics/projects/", api.RequireAdmin(http.HandlerFunc(api.AdminAnalyticsProject), false))
	mux.Handle("/api/admin/analytics/users", api.RequireAdmin(http.HandlerFunc(api.AdminAnalyticsUsers), false))
	mux.Handle("/api/admin/projects", api.RequireAdmin(http.HandlerFunc(api.AdminProjects), true))
	mux.Handle("/api/admin/projects/", api.RequireAdmin(http.HandlerFunc(api.AdminProjects), true))
	mux.Handle("/admin", staticFiles(cfg.FrontendDir))
	mux.Handle("/admin.css", staticFiles(cfg.FrontendDir))
	mux.Handle("/admin.js", staticFiles(cfg.FrontendDir))
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		handlers.WriteError(w, http.StatusNotFound, "not_found", "API endpoint not found.")
	}))
	mux.Handle("/", staticFiles(cfg.FrontendDir))
	return mux
}

func staticFiles(frontendDir string) http.Handler {
	files := map[string]string{
		"/":           "index.html",
		"/index.html": "index.html",
		"/styles.css": "styles.css",
		"/script.js":  "script.js",
		"/admin":      "admin.html",
		"/admin.css":  "admin.css",
		"/admin.js":   "admin.js",
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			handlers.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use GET or HEAD for this resource.")
			return
		}

		filename, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, filepath.Join(frontendDir, filename))
	})
}

func adminSessionHandler(api *handlers.API) http.Handler {
	loginHandler := middleware.RateLimit(8, time.Minute)(http.HandlerFunc(api.AdminSession))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			loginHandler.ServeHTTP(w, r)
			return
		}
		api.RequireAdmin(http.HandlerFunc(api.AdminSession), r.Method != http.MethodGet).ServeHTTP(w, r)
	})
}

func analyticsRateKey(r *http.Request) string {
	cookie, err := r.Cookie("portfolio_analytics_visitor")
	if err != nil {
		return clientRateKey(r)
	}
	hash := sha256.Sum256([]byte(cookie.Value))
	return "visitor:" + hex.EncodeToString(hash[:])
}

func projectRateKey(r *http.Request) string {
	if projectID := handlers.ReportingProjectID(r.Context()); projectID != "" {
		return "project:" + projectID
	}
	return clientRateKey(r)
}

func clientRateKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		return r.RemoteAddr
	}
	return host
}
