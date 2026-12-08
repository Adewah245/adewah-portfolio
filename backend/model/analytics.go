package model

type VisitorEvent struct {
	IdempotencyKey  string
	EventType       string
	ProjectID       string
	VisitorHash     string
	SessionHash     string
	ProjectUserHash string
	Path            string
	ReferrerHost    string
	DeviceCategory  string
	BrowserCategory string
}

type ProjectRegistration struct {
	ProjectID         string
	UserRefHash       string
	IdentityRefHash   string
	IdempotencyKey    string
	IdentityConsented bool
}

type ProjectActivity struct {
	ProjectID      string
	UserRefHash    string
	EventType      string
	IdempotencyKey string
}
