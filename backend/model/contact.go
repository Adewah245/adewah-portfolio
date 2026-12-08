package model

const (
	MaxContactNameLength    = 100
	MaxContactEmailLength   = 254
	MaxContactMessageLength = 5000
)

type ContactMessage struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Message string `json:"message"`
}
