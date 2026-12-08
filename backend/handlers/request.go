package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

var errJSONContentTypeRequired = errors.New("application/json content type required")

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, destination any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errJSONContentTypeRequired
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("request must contain one JSON value")
	}
	return nil
}

func writeDecodeError(w http.ResponseWriter, err error, code, message string) {
	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		WriteError(w, http.StatusRequestEntityTooLarge, "request_too_large", "The request body is too large.")
		return
	}
	if errors.Is(err, errJSONContentTypeRequired) {
		WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the request as JSON.")
		return
	}
	WriteError(w, http.StatusBadRequest, code, message)
}
