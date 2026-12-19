package service

import "errors"

// ErrorKind classifies service errors for HTTP mapping.
type ErrorKind string

const (
	KindValidation       ErrorKind = "validation_error"
	KindUnauthorized     ErrorKind = "unauthorized"
	KindNotFound         ErrorKind = "not_found"
	KindConflict         ErrorKind = "conflict"
	KindUnsupportedMedia ErrorKind = "unsupported_media_type"
	KindPayloadTooLarge  ErrorKind = "payload_too_large"
	KindNotImplemented   ErrorKind = "not_implemented"
	KindMLEngine         ErrorKind = "ml_engine_error"
)

// Error is a business-rule violation the API can present to the client.
// Anything that is not an *Error is unexpected and becomes a 500.
type Error struct {
	Kind    ErrorKind
	Message string
}

func (e *Error) Error() string { return string(e.Kind) + ": " + e.Message }

func newErr(kind ErrorKind, message string) *Error { return &Error{Kind: kind, Message: message} }

// AsError extracts an *Error from err, reporting ok=false for anything else.
func AsError(err error) (*Error, bool) {
	if e, ok := errors.AsType[*Error](err); ok {
		return e, true
	}
	return nil, false
}
