package runtimeapi

import (
	"fmt"
	"time"
)

// ErrorKind classifies failures at the Runtime API boundary.
type ErrorKind uint8

const (
	ErrorAuthentication ErrorKind = iota
	ErrorConfiguration
	ErrorRequest
	ErrorSnapshot
)

// Error contains safe diagnostic information. It never contains credentials
// or response bodies.
type Error struct {
	Kind       ErrorKind
	Operation  string
	Message    string
	StatusCode int
	RetryAfter time.Duration
	Path       string
	Err        error
}

// Error returns the safe operation and message without response bodies or credentials.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}

	if e.Operation == "" {
		return e.Message
	}

	return fmt.Sprintf("%s: %s", e.Operation, e.Message)
}

// Unwrap returns the underlying transport or context error, when available.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

func configurationError(operation, message string) *Error {
	return &Error{Kind: ErrorConfiguration, Operation: operation, Message: message}
}

func snapshotError(path, detail string) *Error {
	return &Error{
		Kind:      ErrorSnapshot,
		Operation: "decode snapshot",
		Message:   "invalid runtime snapshot at " + path + ": " + detail,
		Path:      path,
	}
}
