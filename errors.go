package featuregate

import (
	"errors"
	"fmt"
	"time"

	"github.com/featuregate/featuregate-go/internal/runtimeapi"
)

var (
	// ErrAuthentication identifies a runtime API key rejected by FeatureGate.
	ErrAuthentication = errors.New("featuregate: authentication failed")
	// ErrConfiguration identifies invalid client configuration or a non-retryable response.
	ErrConfiguration = errors.New("featuregate: invalid configuration")
	// ErrRequest identifies a transient snapshot request failure.
	ErrRequest = errors.New("featuregate: request failed")
	// ErrSnapshot identifies an invalid runtime snapshot.
	ErrSnapshot = errors.New("featuregate: invalid snapshot")
	// ErrClosed identifies an operation attempted after the client was closed.
	ErrClosed = errors.New("featuregate: client is closed")
)

// ErrorKind categorizes an SDK error.
type ErrorKind string

const (
	ErrorKindAuthentication ErrorKind = "authentication"
	ErrorKindConfiguration  ErrorKind = "configuration"
	ErrorKindRequest        ErrorKind = "request"
	ErrorKindSnapshot       ErrorKind = "snapshot"
	ErrorKindClosed         ErrorKind = "closed"
)

// Error contains safe, structured information about an SDK failure.
// Runtime API keys and response bodies are never included.
type Error struct {
	// Kind is the stable category used by errors.Is and health reporting.
	Kind ErrorKind
	// Operation identifies the SDK operation that failed.
	Operation string
	// Message is a credential-safe description suitable for logs.
	Message string
	// StatusCode is the HTTP response status, or zero when no response exists.
	StatusCode int
	// RetryAfter is the server-requested minimum retry delay, or zero when absent.
	RetryAfter time.Duration
	// Path identifies the invalid field for snapshot errors.
	Path string
	// Err is the underlying transport or context error, when available.
	Err error
}

// Error returns a credential-safe description of the failure.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}

	message := e.Message

	if message == "" {
		message = string(e.Kind)
	}

	if e.Operation != "" {
		return fmt.Sprintf("featuregate: %s: %s", e.Operation, message)
	}

	return "featuregate: " + message
}

// Unwrap returns the underlying failure, when one is available.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

// Is enables errors.Is checks against FeatureGate's category sentinels.
func (e *Error) Is(target error) bool {
	if e == nil {
		return false
	}

	switch target {
	case ErrAuthentication:
		return e.Kind == ErrorKindAuthentication
	case ErrConfiguration:
		return e.Kind == ErrorKindConfiguration
	case ErrRequest:
		return e.Kind == ErrorKindRequest
	case ErrSnapshot:
		return e.Kind == ErrorKindSnapshot
	case ErrClosed:
		return e.Kind == ErrorKindClosed

	default:
		return false
	}
}

func configurationError(operation, message string) *Error {
	return &Error{Kind: ErrorKindConfiguration, Operation: operation, Message: message}
}

func closedError(operation string) *Error {
	return &Error{Kind: ErrorKindClosed, Operation: operation, Message: "client is closed"}
}

// runtimeAPIError translates the private protocol error into the stable public
// error surface. Internal package types must never escape through the SDK API.
func runtimeAPIError(err error) error {
	var remoteError *runtimeapi.Error

	if !errors.As(err, &remoteError) {
		return err
	}

	kind := ErrorKindRequest

	switch remoteError.Kind {
	case runtimeapi.ErrorAuthentication:
		kind = ErrorKindAuthentication
	case runtimeapi.ErrorConfiguration:
		kind = ErrorKindConfiguration
	case runtimeapi.ErrorRequest:
		kind = ErrorKindRequest
	case runtimeapi.ErrorSnapshot:
		kind = ErrorKindSnapshot
	}

	return &Error{
		Kind:       kind,
		Operation:  remoteError.Operation,
		Message:    remoteError.Message,
		StatusCode: remoteError.StatusCode,
		RetryAfter: remoteError.RetryAfter,
		Path:       remoteError.Path,
		Err:        remoteError.Err,
	}
}
