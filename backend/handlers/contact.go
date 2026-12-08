package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"adewah-portfolio/backend/model"
)

const (
	maxContactBodyBytes = 24 * 1024
	contactSaveTimeout  = 8 * time.Second
)

func (api *API) CreateContact(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Use POST for this endpoint.")
		return
	}
	if api.store == nil {
		WriteError(w, http.StatusServiceUnavailable, "contact_unavailable", "Contact submissions are temporarily unavailable.")
		return
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the contact form as JSON.")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxContactBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var message model.ContactMessage
	if err := decoder.Decode(&message); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			WriteError(w, http.StatusRequestEntityTooLarge, "request_too_large", "The contact message is too large.")
			return
		}
		WriteError(w, http.StatusBadRequest, "invalid_json", "Send a valid JSON contact message.")
		return
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Send one JSON object per request.")
		return
	}

	message.Name = strings.TrimSpace(message.Name)
	message.Email = strings.TrimSpace(message.Email)
	message.Message = strings.TrimSpace(message.Message)
	if message.Name == "" || utf8.RuneCountInString(message.Name) > model.MaxContactNameLength || hasDisallowedControls(message.Name, false) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_name", "Name is required and must be 100 characters or fewer.")
		return
	}
	if !validEmail(message.Email) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_email", "Enter a valid email address.")
		return
	}
	if message.Message == "" || utf8.RuneCountInString(message.Message) > model.MaxContactMessageLength || hasDisallowedControls(message.Message, true) {
		WriteError(w, http.StatusUnprocessableEntity, "invalid_message", "Message is required and must be 5000 characters or fewer.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), contactSaveTimeout)
	defer cancel()
	if err := api.store.SaveContact(ctx, message); err != nil {
		api.logger.Error("save contact message", "error", err)
		WriteError(w, http.StatusInternalServerError, "contact_save_failed", "Your message could not be saved. Please try again later.")
		return
	}

	writeJSON(w, api.logger, http.StatusCreated, map[string]string{
		"message": "Thanks, your message was received.",
	})
}

func validEmail(value string) bool {
	if value == "" || utf8.RuneCountInString(value) > model.MaxContactEmailLength || hasDisallowedControls(value, false) {
		return false
	}
	address, err := mail.ParseAddress(value)
	return err == nil && address.Address == value
}

func hasDisallowedControls(value string, allowMessageWhitespace bool) bool {
	for _, character := range value {
		if unicode.IsControl(character) {
			if allowMessageWhitespace && (character == '\n' || character == '\r' || character == '\t') {
				continue
			}
			return true
		}
	}
	return false
}
