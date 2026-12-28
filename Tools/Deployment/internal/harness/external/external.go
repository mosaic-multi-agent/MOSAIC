// Package external implements domain.HarnessModule over a JSON-over-stdio child process protocol.
// It translates each HarnessModule method call into a single-line JSON request sent to the
// child process's stdin and reads the single-line JSON response from its stdout. Version
// negotiation, timeouts, and error distinction (missing executable, non-zero exit, malformed JSON,
// timeout) are handled here so callers cannot encounter a silent wrong result.
//
// Wire protocol: one JSON object per line on stdin (request) and stdout (response).
// Construction performs the "handshake", which describes the harness. Every response must
// carry the protocol version; any other version refuses the module.
//
// Every failed request is a *RequestError naming the request. A failure that ends the module
// process is kept, and later requests report it until Close().
//
// Error taxonomy (for callers that need to distinguish failure modes):
//   - ErrExecutableNotFound: the executable file does not exist or is not executable.
//   - ErrNonZeroExit: the module process exited with a non-zero status before responding.
//   - ErrMalformedResponse: the module wrote JSON that does not match the expected response shape.
//   - ErrEmptyResponse: the module wrote nothing to stdout before closing or exiting.
//   - ErrTimeout: the module did not respond within the configured timeout.
//   - ErrProtocolMismatch: the module answered with an incompatible protocol version.
//
// Close() and reconnect behaviour: Close() ends the child process through its stdin.
// If a method is called on a closed adapter, the adapter reconnects automatically by spawning a
// new subprocess. This makes the adapter safe to use with the shared contract test suite, which
// calls Close() as part of its universal invariants and then continues exercising per-method
// behaviour on the same adapter instance.
package external

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"mosaic-deploy/internal/domain"
)

// ProtocolVersion is the version this host implementation speaks. A module must answer with
// this version; any other value refuses the module.
const ProtocolVersion = "3.0"

// Options configures the external module adapter.
type Options struct {
	// Timeout is the per-request deadline. If zero, a default of 30 seconds is used.
	// A module that does not respond within this period triggers ErrTimeout.
	Timeout time.Duration
}

// Sentinel errors returned by the external adapter. Tests use errors.Is to distinguish them.
var (
	// ErrExecutableNotFound is returned when the executable path does not exist or cannot be
	// executed. It is returned at New() time so callers get immediate feedback.
	ErrExecutableNotFound = errors.New("external harness executable not found")

	// ErrNonZeroExit is returned when the module process exits with a non-zero status code,
	// or is terminated, without writing a valid response. The error message includes the exit code and any
	// stderr output captured from the module.
	ErrNonZeroExit = errors.New("external harness exited with non-zero status")

	// ErrMalformedResponse is returned when the module writes output that is not valid JSON,
	// an invalid response envelope, a wrong response id or a result that breaks a rule of the
	// protocol.
	ErrMalformedResponse = errors.New("malformed response from external harness")

	// ErrEmptyResponse is returned when the module closes stdout without writing any response
	// line. This is distinct from ErrNonZeroExit: the process may have exited zero but sent
	// nothing.
	ErrEmptyResponse = errors.New("external harness wrote no response")

	// ErrTimeout is returned when the module does not produce a response within the configured
	// timeout. The module process is killed after this error is returned.
	ErrTimeout = errors.New("external harness request timed out")

	// ErrProtocolMismatch is returned when the module answers with a protocol version that
	// this host does not support. The harness is unusable; callers should display a clear
	// message indicating a version incompatibility.
	ErrProtocolMismatch = errors.New("external harness protocol version mismatch")
)

// adapter implements domain.ExternalHarnessModule by communicating with a persistent child
// process over the JSON-over-stdio protocol.
//
// The adapter supports transparent reconnection: if Close() is called and a method is
// subsequently invoked, the adapter reconnects by spawning a new subprocess. This makes the
// adapter compatible with the shared contract test suite, which calls Close() during its
// universal invariants and then continues exercising per-method behaviour.
type adapter struct {
	// Immutable configuration (used for reconnect).
	execPath string
	timeout  time.Duration

	// Protected by mu.
	mu   sync.Mutex
	ref  domain.HarnessRef
	desc *domain.HarnessDescriptor // as described by the last successful handshake
	conn *liveConn                 // nil when no module process is running

	failure    error       // the failure that ended the module; kept until Close
	runFailure error       // the first failed request of the run; kept until Close
	text       harnessText // the harness text of the run; reset by Close
}

// New starts the module at execPath, performs the handshake and returns the usable module.
//
// Returns ErrExecutableNotFound if execPath does not exist or is not executable. A failed
// handshake returns a *RequestError, and the process has ended.
//
// The returned module manages a subprocess. Callers should call Close() when done. Close() is
// idempotent and the module reconnects automatically if a method is called after Close().
func New(execPath string, opts Options) (domain.ExternalHarnessModule, error) {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	c, desc, err := startLiveConn(execPath, timeout)
	if err != nil {
		return nil, err
	}

	return &adapter{
		execPath: execPath,
		timeout:  timeout,
		ref:      newRef(execPath, desc),
		desc:     desc,
		conn:     c,
	}, nil
}

// ensureConn returns the live connection, restarting the module if Close() was called.
// After a failure that ended the module it returns that failure and starts nothing.
// Must be called with a.mu held.
func (a *adapter) ensureConn() (*liveConn, error) {
	if a.failure != nil {
		return nil, a.failure
	}
	if a.conn != nil {
		return a.conn, nil
	}
	c, desc, err := startLiveConn(a.execPath, a.timeout)
	if err == nil && desc.ID != a.ref.ID {
		c.end()
		err = &RequestError{Method: handshakeMethod, Err: fmt.Errorf(
			"%w: the restarted module reports id %q, it was %q", ErrMalformedResponse, desc.ID, a.ref.ID)}
	}
	if err != nil {
		a.failure = err
		return nil, err
	}
	a.conn = c
	a.desc = desc
	a.ref = newRef(a.execPath, desc)
	return c, nil
}

// request sends one request and hands its result to decode, keeping the first failure of
// the run.
func (a *adapter) request(method string, params any, decode func(json.RawMessage) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.requestLocked(method, params, decode)
}

// requestLocked is request for callers that hold a.mu.
func (a *adapter) requestLocked(method string, params any, decode func(json.RawMessage) error) error {
	err := a.exchange(method, params, decode)
	a.keepRunFailure(err)
	return err
}

// keepRunFailure remembers err when it is the first failure of the run. Must be called with
// a.mu held.
func (a *adapter) keepRunFailure(err error) {
	// An unsupported artifact is a normal answer.
	if err != nil && a.runFailure == nil && !errors.Is(err, domain.ErrArtifactUnsupported) {
		a.runFailure = err
	}
}

// exchange performs one request. A nil params sends none. An error of decode names a rule the
// result breaks; the module stays usable after it.
func (a *adapter) exchange(method string, params any, decode func(json.RawMessage) error) error {
	var paramsJSON json.RawMessage
	if params != nil {
		data, err := json.Marshal(params)
		if err != nil {
			return fmt.Errorf("marshal %s params: %w", method, err)
		}
		paramsJSON = data
	}

	c, err := a.ensureConn()
	if err != nil {
		return err
	}

	resp, err := c.roundTrip(method, paramsJSON, a.timeout)
	if err != nil {
		a.conn = nil
		a.failure = &RequestError{Method: method, Err: err}
		return a.failure
	}
	if resp.Error != nil {
		return errorResponse(method, resp.Error)
	}
	if err := decode(resp.Result); err != nil {
		return &RequestError{Method: method, Err: fmt.Errorf("%w: %s result: %v", ErrMalformedResponse, method, err)}
	}
	return nil
}

// Ref returns identity and provenance. Two calls return equal values.
func (a *adapter) Ref() domain.HarnessRef {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ref
}

// Descriptor returns the harness described by the handshake, with the injection versions once
// the run has loaded the harness text. It starts no process. Callers must treat it as
// read-only.
func (a *adapter) Descriptor() *domain.HarnessDescriptor {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.text.desc != nil {
		return a.text.desc
	}
	return a.desc
}

// Close closes the module's stdin, waits for it to exit and kills it if it does not. It ends
// the run, forgetting failures and harness text, and is idempotent.
//
// After Close(), the adapter reconnects automatically on the next method call by spawning a
// new subprocess and re-performing the handshake.
func (a *adapter) Close() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn != nil {
		a.conn.shutdown()
		a.conn = nil
	}
	a.failure = nil
	a.runFailure = nil
	a.text = harnessText{}
	return nil
}
