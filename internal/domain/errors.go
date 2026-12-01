// Package domain holds the Scopus entities and error kinds. It has no
// dependencies on transport, storage or the Elsevier wire format.
package domain

import (
	"errors"
	"fmt"
)

// ErrorKind classifies failures so adapters and use cases can react without
// inspecting messages.
type ErrorKind int

const (
	KindAPI             ErrorKind = iota // unexpected upstream response
	KindAuth                             // 401/403: key, entitlement or network
	KindNotFound                         // 404 or empty record
	KindRateLimit                        // 429 after retries, or quota exhausted
	KindNetwork                          // never reached Elsevier
	KindValidation                       // caller input rejected before any request
	KindOverloaded                       // local backpressure: too many concurrent requests
	KindUnauthenticated                  // no credentials supplied to this server
)

// Error is the single error type crossing layer boundaries.
type Error struct {
	Kind       ErrorKind
	StatusCode int // upstream HTTP status, 0 when unknown
	Message    string
	RetryAfter float64 // seconds, for KindRateLimit/KindOverloaded when known
	cause      error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.cause }

// NewError builds a domain error.
func NewError(kind ErrorKind, status int, format string, args ...any) *Error {
	return &Error{Kind: kind, StatusCode: status, Message: fmt.Sprintf(format, args...)}
}

// Wrap attaches a cause without exposing its text.
func (e *Error) Wrap(cause error) *Error { e.cause = cause; return e }

// Validation is a shorthand for caller input errors.
func Validation(format string, args ...any) *Error {
	return NewError(KindValidation, 0, format, args...)
}

// MalformedUpstream reports a response that does not match the documented shape.
func MalformedUpstream(msg string) *Error { return NewError(KindAPI, 0, "%s", msg) }

// KindOf returns the kind of err, or KindAPI for foreign errors.
func KindOf(err error) ErrorKind {
	var de *Error
	if errors.As(err, &de) {
		return de.Kind
	}
	return KindAPI
}

// IsKind reports whether err is a domain error of the given kind.
func IsKind(err error, kind ErrorKind) bool {
	var de *Error
	return errors.As(err, &de) && de.Kind == kind
}

// StatusOf returns the upstream status code carried by err, or 0.
func StatusOf(err error) int {
	var de *Error
	if errors.As(err, &de) {
		return de.StatusCode
	}
	return 0
}
