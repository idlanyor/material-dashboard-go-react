package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	netmail "net/mail"
	"strings"
)

const maxBodyBytes = 1 << 20

// document is the JSON:API request body the frontend sends:
// { "data": { "type": "...", "attributes": { ... } } }
type document[T any] struct {
	Data struct {
		Type       string `json:"type"`
		Attributes T      `json:"attributes"`
	} `json:"data"`
}

// readAttributes decodes data.attributes. It accepts both
// application/vnd.api+json and application/json bodies.
func readAttributes[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var doc document[T]
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&doc); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorList("Request body is too large."))
		} else {
			writeJSON(w, http.StatusBadRequest, errorList("Request body must be a JSON:API document with data.attributes."))
		}
		return doc.Data.Attributes, false
	}
	if _, err := dec.Token(); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, errorList("Request body must contain a single JSON document."))
		return doc.Data.Attributes, false
	}
	return doc.Data.Attributes, true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/vnd.api+json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}

// errorList is the { errors: [ { detail } ] } shape used by /login.
func errorList(detail string) map[string]any {
	return map[string]any{"errors": []map[string]string{{"detail": detail}}}
}

// fieldErrors is the { errors: { field: [ message ] } } shape used by the
// password and profile endpoints.
func fieldErrors(field, msg string) map[string]any {
	return map[string]any{"errors": map[string][]string{field: {msg}}}
}

func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// validEmail accepts a bare address such as name@example.com.
func validEmail(s string) bool {
	if s == "" || len(s) > 254 || strings.ContainsAny(s, "\r\n<>\" ") {
		return false
	}
	a, err := netmail.ParseAddress(s)
	if err != nil || a.Address != s {
		return false
	}
	at := strings.LastIndex(s, "@")
	return at > 0 && strings.Contains(s[at+1:], ".")
}

// checkPassword enforces the length rules. bcrypt ignores (and the Go
// library rejects) passwords longer than 72 bytes.
func checkPassword(p string) string {
	switch {
	case len(p) < 8:
		return "The password should have at least 8 characters."
	case len(p) > 72:
		return "The password may not be longer than 72 characters."
	}
	return ""
}
