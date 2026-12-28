package external

// The connection to one module process: starting it, exchanging one request and response at a
// time, finding the cause when an exchange fails, and ending the process.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"mosaic-common/fatal"
)

const (
	// shutdownGrace is how long a module may take to exit after its stdin is closed.
	shutdownGrace = 3 * time.Second
	// exitWindow is how long a module that closed its pipes may take to finish exiting.
	exitWindow = 5 * time.Second
	// outputDrainDelay bounds the wait for stderr when another process still holds it open
	// after the module exited.
	outputDrainDelay = time.Second
)

// wireRequest is the JSON envelope sent to the module on stdin for each method call.
type wireRequest struct {
	Protocol string          `json:"protocol"`
	ID       string          `json:"id"`
	Method   string          `json:"method"`
	Params   json.RawMessage `json:"params,omitempty"`
}

// wireResponse is the JSON envelope received from the module on stdout.
type wireResponse struct {
	Protocol string          `json:"protocol"`
	ID       json.RawMessage `json:"id"`
	Result   json.RawMessage `json:"result,omitempty"`
	Error    *wireRespError  `json:"error,omitempty"`
}

// wireRespError carries a structured error from the module.
type wireRespError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// liveConn holds the state of one module process.
type liveConn struct {
	cmd     *exec.Cmd
	stdinW  *os.File
	stdoutR *os.File
	dec     *json.Decoder
	nextID  atomic.Uint64

	// stderr and cmd.ProcessState may be read only after exited is closed.
	stderr bytes.Buffer
	exited chan struct{}
}

// startProcess starts the module executable with pipes on stdin and stdout.
// The module inherits the host environment unchanged.
func startProcess(execPath string) (*liveConn, error) {
	if _, err := os.Stat(execPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("%w: %s", ErrExecutableNotFound, execPath)
	}

	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("create stdin pipe: %w", err)
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		stdinR.Close()
		stdinW.Close()
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	// The ends that belong to the child are not needed here once it has started.
	defer stdinR.Close()
	defer stdoutW.Close()

	c := &liveConn{
		stdinW:  stdinW,
		stdoutR: stdoutR,
		dec:     json.NewDecoder(stdoutR),
		exited:  make(chan struct{}),
	}
	if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(execPath), ".bat") {
		c.cmd = exec.Command("cmd", "/c", execPath)
	} else {
		c.cmd = exec.Command(execPath)
	}
	c.cmd.Stdin = stdinR
	c.cmd.Stdout = stdoutW
	c.cmd.Stderr = &c.stderr
	c.cmd.WaitDelay = outputDrainDelay

	if err := c.cmd.Start(); err != nil {
		stdinW.Close()
		stdoutR.Close()
		return nil, fmt.Errorf("%w: %v", ErrExecutableNotFound, err)
	}

	go func() {
		defer fatal.Recover()
		// The exit status is read from ProcessState, so the error adds nothing.
		_ = c.cmd.Wait()
		close(c.exited)
	}()
	return c, nil
}

// roundTrip sends one request and returns the module's response. An error means the
// connection can no longer be used; the process has ended when roundTrip returns it.
func (c *liveConn) roundTrip(method string, params json.RawMessage, timeout time.Duration) (wireResponse, error) {
	id := fmt.Sprintf("%d", c.nextID.Add(1))
	line, err := json.Marshal(wireRequest{Protocol: ProtocolVersion, ID: id, Method: method, Params: params})
	if err != nil {
		c.end()
		return wireResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	type exchange struct {
		raw      json.RawMessage
		writeErr error
		readErr  error
	}
	ch := make(chan exchange, 1)
	go func() {
		defer fatal.Recover()
		var x exchange
		if _, x.writeErr = c.stdinW.Write(append(line, '\n')); x.writeErr == nil {
			x.readErr = c.dec.Decode(&x.raw)
		}
		ch <- x
	}()

	select {
	case x := <-ch:
		var resp wireResponse
		var syntaxErr *json.SyntaxError
		switch {
		case x.writeErr != nil:
			err = c.deathCause(x.writeErr)
		case errors.As(x.readErr, &syntaxErr):
			err = fmt.Errorf("%w: output is not JSON: %v", ErrMalformedResponse, x.readErr)
		case x.readErr != nil:
			err = c.deathCause(x.readErr)
		default:
			resp, err = parseResponse(x.raw, id)
		}
		if err != nil {
			c.end()
			return wireResponse{}, err
		}
		return resp, nil
	case <-time.After(timeout):
		c.end()
		return wireResponse{}, ErrTimeout
	}
}

// parseResponse validates the envelope: protocol version first, then id, then the rest.
func parseResponse(raw json.RawMessage, id string) (wireResponse, error) {
	var resp wireResponse
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return resp, fmt.Errorf("%w: response is not a JSON object", ErrMalformedResponse)
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return resp, fmt.Errorf("%w: %v", ErrMalformedResponse, err)
	}
	if resp.Protocol != ProtocolVersion {
		return resp, fmt.Errorf("%w: module speaks %q, host requires %q",
			ErrProtocolMismatch, resp.Protocol, ProtocolVersion)
	}

	var gotID string
	if err := json.Unmarshal(resp.ID, &gotID); err != nil || gotID != id {
		return resp, fmt.Errorf("%w: response id %s does not match request id %q",
			ErrMalformedResponse, orMissing(resp.ID), id)
	}

	hasResult := len(resp.Result) > 0 && string(resp.Result) != "null"
	if hasResult == (resp.Error != nil) {
		return resp, fmt.Errorf("%w: response needs exactly one of result and error", ErrMalformedResponse)
	}
	return resp, nil
}

func orMissing(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "(missing)"
	}
	return string(raw)
}

// deathCause describes why a module stopped talking. It waits for the process to exit, so
// that the exit status and the complete stderr are available.
func (c *liveConn) deathCause(ioErr error) error {
	select {
	case <-c.exited:
	case <-time.After(exitWindow):
		c.end()
		return fmt.Errorf("%w: the module closed its pipes without exiting: %v%s",
			ErrEmptyResponse, ioErr, c.stderrSuffix())
	}

	state := c.cmd.ProcessState
	switch code := state.ExitCode(); {
	case code == 0:
		return fmt.Errorf("%w: exit status 0%s", ErrEmptyResponse, c.stderrSuffix())
	case code > 0:
		return fmt.Errorf("%w: exit status %d%s", ErrNonZeroExit, code, c.stderrSuffix())
	default:
		return fmt.Errorf("%w: %s%s", ErrNonZeroExit, state.String(), c.stderrSuffix())
	}
}

// stderrSuffix returns the module's stderr as an error text suffix. It returns "" when the
// module wrote nothing or has not exited.
func (c *liveConn) stderrSuffix() string {
	select {
	case <-c.exited:
	default:
		return ""
	}
	if text := strings.TrimSpace(c.stderr.String()); text != "" {
		return ": stderr: " + text
	}
	return ""
}

// shutdown closes the module's stdin, lets it exit by itself within the grace period and
// kills it otherwise.
func (c *liveConn) shutdown() {
	c.stdinW.Close()
	select {
	case <-c.exited:
	case <-time.After(shutdownGrace):
	}
	c.end()
}

// end kills the process if it is still running, waits for it and releases the pipes.
func (c *liveConn) end() {
	select {
	case <-c.exited:
	default:
		killProcessTree(c.cmd.Process)
		select {
		case <-c.exited:
		case <-time.After(exitWindow):
			// The tree kill did not take effect; end at least the module process itself.
			_ = c.cmd.Process.Kill()
			<-c.exited
		}
	}
	c.stdinW.Close()
	c.stdoutR.Close()
}
