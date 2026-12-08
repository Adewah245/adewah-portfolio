package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"adewah-portfolio/backend/model"
)

type Store interface {
	PingContext(context.Context) error
	SaveContact(context.Context, model.ContactMessage) error
}

type ProjectStore interface {
	ListProjects(context.Context) ([]model.Project, error)
	GetProject(context.Context, string) (model.Project, error)
	CreateProject(context.Context, model.Project) error
	UpdateProject(context.Context, model.Project) error
	SetDeploymentStatus(context.Context, string, string) error
	SetTrackingEnabled(context.Context, string, bool) error
}

type AnalyticsStore interface {
	RecordVisitorEvent(context.Context, model.VisitorEvent) (bool, error)
	RevokeVisitorConsent(context.Context, string) error
	RecordRegistration(context.Context, model.ProjectRegistration) (bool, error)
	RecordActivity(context.Context, model.ProjectActivity) (bool, error)
	SetIdentityLink(context.Context, string, string, string, bool) error
	AnalyticsOverview(context.Context) (model.AnalyticsOverview, error)
	ProjectAnalytics(context.Context, string) (model.ProjectAnalytics, error)
	ProjectAnalyticsList(context.Context) ([]model.ProjectAnalytics, error)
	VisitorAnalytics(context.Context, int) (model.VisitorAnalytics, error)
	UserAnalytics(context.Context, int) (model.UserAnalytics, error)
}

type CredentialStore interface {
	RotateProjectCredential(context.Context, string, string, []byte) error
	AuthenticateProjectCredential(context.Context, string, []byte) (string, error)
}

type AdminStore interface {
	CreateFirstAdmin(context.Context, string, string, []byte) error
	AdminByEmail(context.Context, string) (model.AdminAccount, error)
	CreateAdminSession(context.Context, []byte, []byte, string, time.Time) error
	FindAdminSession(context.Context, []byte) (model.AdminSession, error)
	DeleteAdminSession(context.Context, []byte) error
	WriteAuditLog(context.Context, string, string, string, string, any) error
	AuditRecent(context.Context, int) ([]json.RawMessage, error)
}

type Options struct {
	AnalyticsHashKey []byte
	AllowedOrigins   []string
	CookieSecure     bool
}

type API struct {
	store          Store
	projects       ProjectStore
	analytics      AnalyticsStore
	credentials    CredentialStore
	admin          AdminStore
	logger         *slog.Logger
	analyticsKey   []byte
	allowedOrigins []string
	cookieSecure   bool
}

func New(store Store, logger *slog.Logger, options ...Options) *API {
	if logger == nil {
		logger = slog.Default()
	}
	api := &API{store: store, logger: logger}
	if projectStore, ok := store.(ProjectStore); ok {
		api.projects = projectStore
	}
	if analyticsStore, ok := store.(AnalyticsStore); ok {
		api.analytics = analyticsStore
	}
	if credentialStore, ok := store.(CredentialStore); ok {
		api.credentials = credentialStore
	}
	if adminStore, ok := store.(AdminStore); ok {
		api.admin = adminStore
	}
	if len(options) > 0 {
		api.analyticsKey = append([]byte(nil), options[0].AnalyticsHashKey...)
		api.allowedOrigins = append([]string(nil), options[0].AllowedOrigins...)
		api.cookieSecure = options[0].CookieSecure
	}
	return api
}

const healthCheckTimeout = 2 * time.Second
