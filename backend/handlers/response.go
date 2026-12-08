package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error apiError `json:"error"`
}

func writeJSON(w http.ResponseWriter, logger *slog.Logger, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		logger.Error("write JSON response", "error", err)
	}
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, slog.Default(), status, errorResponse{
		Error: apiError{Code: code, Message: message},
	})
}
