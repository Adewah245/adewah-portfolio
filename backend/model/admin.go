package model

import (
	"time"
	"unicode/utf8"
)

const (
	MinAdminPasswordLength = 6
	MaxAdminPasswordLength = 14
)

func ValidAdminPassword(password string) bool {
	if !utf8.ValidString(password) {
		return false
	}
	length := utf8.RuneCountInString(password)
	return length >= MinAdminPasswordLength && length <= MaxAdminPasswordLength
}

type AdminAccount struct {
	ID           string
	Email        string
	PasswordHash []byte
}

type AdminSession struct {
	ID        string
	Email     string
	Role      string
	CSRFHash  []byte
	ExpiresAt time.Time
}
