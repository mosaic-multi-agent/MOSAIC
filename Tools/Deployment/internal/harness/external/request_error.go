package external

import (
	"fmt"

	"mosaic-deploy/internal/domain"
)

// RequestError is the error of every failed module request, including the handshake.
type RequestError struct {
	Method  string // protocol method, e.g. "tools"
	Code    string // error.code of an error response; empty otherwise
	Message string // error.message of an error response; empty otherwise
	Err     error  // the kind of failure; nil for an error response without a kind
}

// Error returns the text naming the request and the cause.
func (e *RequestError) Error() string {
	cause := e.Message
	if cause == "" {
		cause = e.Code
	}
	if cause == "" {
		if e.Err != nil {
			cause = e.Err.Error()
		} else {
			cause = "the module reported an error without code or message"
		}
	}
	return fmt.Sprintf("harness module request %q failed: %s", e.Method, cause)
}

// Unwrap returns Err.
func (e *RequestError) Unwrap() error {
	return e.Err
}

// errorResponse converts a module's error response, mapping well-known codes to their kinds.
func errorResponse(method string, wire *wireRespError) *RequestError {
	e := &RequestError{Method: method, Code: wire.Code, Message: wire.Message}
	switch {
	case wire.Code == "unsupported_artifact" && method == "target_path":
		e.Err = &domain.ArtifactUnsupportedError{Reason: wire.Message}
	}
	return e
}
