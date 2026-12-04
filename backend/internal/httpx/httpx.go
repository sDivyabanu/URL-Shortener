// Package httpx contains JSON request/response helpers shared by handlers and
// middleware so every error has the same shape:
//
//	{"error": {"code": "validation_error", "message": "...", "fields": {...}}}
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5/middleware"

	"urlshortener/internal/apperror"
)

// ErrorBody is the envelope for error responses.
type ErrorBody struct {
	Error *apperror.Error `json:"error"`
}

// JSON writes v as JSON with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// Error writes err as a JSON error response. Internal errors are logged with
// the request ID and replaced by a generic message.
func Error(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	ae := apperror.As(err)
	status := ae.Status()
	if status >= 500 {
		log.Error("request failed", "request_id", middleware.GetReqID(r.Context()),
			"method", r.Method, "path", r.URL.Path, "err", err)
		ae = apperror.New(apperror.KindInternal, "an internal error occurred")
	}
	JSON(w, status, ErrorBody{Error: ae})
}

// Decode reads a JSON body into dst, rejecting unknown fields, trailing data
// and oversized bodies (the size limit itself is set by middleware).
func Decode(r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		return apperror.Validation("Content-Type must be application/json", nil)
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.As(err, &maxErr):
			return apperror.New(apperror.KindTooLarge, "request body is too large")
		case errors.Is(err, io.EOF):
			return apperror.Validation("request body must not be empty", nil)
		case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
			return apperror.Validation("request body contains malformed JSON", nil)
		case errors.As(err, &typeErr):
			return apperror.Validation("invalid value type", map[string]string{typeErr.Field: "has an invalid type"})
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
			return apperror.Validation("unknown field", map[string]string{field: "is not a recognised field"})
		default:
			return apperror.Validation("invalid request body", nil)
		}
	}
	if dec.More() {
		return apperror.Validation("request body must contain a single JSON object", nil)
	}
	return nil
}
