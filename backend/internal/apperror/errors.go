// Package apperror defines the typed errors shared by services and handlers.
//
// Services return *Error values (or wrap the sentinel kinds below); handlers
// translate them into consistent JSON error responses without leaking
// internal details.
package apperror

import (
	"errors"
	"net/http"
)

// Kind classifies an error for HTTP mapping.
type Kind string

const (
	KindValidation   Kind = "validation_error"
	KindUnauthorized Kind = "unauthorized"
	KindForbidden    Kind = "forbidden"
	KindNotFound     Kind = "not_found"
	KindConflict     Kind = "conflict"
	KindGone         Kind = "gone"
	KindRateLimited  Kind = "rate_limited"
	KindTooLarge     Kind = "payload_too_large"
	KindInternal     Kind = "internal_error"
)

// Error is an application error that is safe to show to clients.
type Error struct {
	Kind    Kind              `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
	// Reason optionally refines the kind (e.g. "expired", "inactive").
	Reason string `json:"reason,omitempty"`
	cause  error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return e.Message + ": " + e.cause.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.cause }

// Status returns the HTTP status code for the error kind.
func (e *Error) Status() int {
	switch e.Kind {
	case KindValidation:
		return http.StatusUnprocessableEntity
	case KindUnauthorized:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindGone:
		return http.StatusGone
	case KindRateLimited:
		return http.StatusTooManyRequests
	case KindTooLarge:
		return http.StatusRequestEntityTooLarge
	default:
		return http.StatusInternalServerError
	}
}

// New creates an Error of the given kind.
func New(kind Kind, msg string) *Error { return &Error{Kind: kind, Message: msg} }

// Validation creates a validation error with per-field messages.
func Validation(msg string, fields map[string]string) *Error {
	return &Error{Kind: KindValidation, Message: msg, Fields: fields}
}

// Gone creates a 410 error with a machine-readable reason.
func Gone(reason, msg string) *Error { return &Error{Kind: KindGone, Message: msg, Reason: reason} }

// Internal wraps an unexpected error; the cause is logged but never exposed.
func Internal(cause error) *Error {
	return &Error{Kind: KindInternal, Message: "an internal error occurred", cause: cause}
}

// Common reusable errors.
var (
	ErrNotFound           = New(KindNotFound, "resource not found")
	ErrUnauthorized       = New(KindUnauthorized, "authentication required")
	ErrInvalidCredentials = New(KindUnauthorized, "invalid email or password")
	ErrInvalidToken       = New(KindUnauthorized, "invalid or expired token")
	ErrForbidden          = New(KindForbidden, "you do not have access to this resource")
	ErrEmailTaken         = New(KindConflict, "an account with this email already exists")
	ErrAliasTaken         = New(KindConflict, "this alias is already in use")
)

// As extracts an *Error from err, or wraps it as an internal error.
func As(err error) *Error {
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	return Internal(err)
}

// Is reports whether err is an *Error of the given kind.
func Is(err error, kind Kind) bool {
	var ae *Error
	return errors.As(err, &ae) && ae.Kind == kind
}
