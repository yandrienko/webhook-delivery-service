package httputil

import (
	"encoding/json"
	"net/http"
)

// WriteJSON writes a JSON response with a stable content type.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if payload == nil {
		return
	}

	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(payload)
}

// WriteError writes a JSON API error response.
func WriteError(w http.ResponseWriter, status int, message string, details map[string]string) {
	type errorResponse struct {
		Error   string            `json:"error"`
		Details map[string]string `json:"details,omitempty"`
	}

	WriteJSON(w, status, errorResponse{
		Error:   message,
		Details: details,
	})
}
