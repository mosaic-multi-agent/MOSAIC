package external

// The handshake: the module describes its harness.

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/descriptor"
)

const handshakeMethod = "handshake"

// startLiveConn starts a module process and performs the handshake. On any error the process
// has ended.
func startLiveConn(execPath string, timeout time.Duration) (*liveConn, *domain.HarnessDescriptor, error) {
	c, err := startProcess(execPath)
	if err != nil {
		return nil, nil, err
	}
	desc, err := performHandshake(c, execPath, timeout)
	if err != nil {
		c.end()
		return nil, nil, err
	}
	return c, desc, nil
}

// performHandshake sends the handshake request and validates the description.
func performHandshake(c *liveConn, execPath string, timeout time.Duration) (*domain.HarnessDescriptor, error) {
	fail := func(err error) (*domain.HarnessDescriptor, error) {
		return nil, &RequestError{Method: handshakeMethod, Err: err}
	}

	resp, err := c.roundTrip(handshakeMethod, nil, timeout)
	if err != nil {
		return fail(err)
	}
	if resp.Error != nil {
		return nil, errorResponse(handshakeMethod, resp.Error)
	}

	var result wireHandshakeResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return fail(fmt.Errorf("%w: handshake result: %v", ErrMalformedResponse, err))
	}
	if len(result.Harness) == 0 || string(result.Harness) == "null" {
		return fail(fmt.Errorf("%w: %w", ErrMalformedResponse, errors.New("harness is missing")))
	}
	desc, err := descriptor.ParseHandshake(result.Harness, "handshake of "+execPath)
	if err != nil {
		return fail(fmt.Errorf("%w: %w", ErrMalformedResponse, err))
	}
	return desc, nil
}

// newRef builds the identity of a usable module from its description.
func newRef(execPath string, desc *domain.HarnessDescriptor) domain.HarnessRef {
	return domain.HarnessRef{
		ID:                 desc.ID,
		DisplayName:        desc.DisplayName,
		Tier:               domain.TierExternal,
		SourcePath:         filepath.Dir(execPath),
		ExecutablePath:     execPath,
		RequiresOptIn:      true,
		Usable:             true,
		ExperimentalReason: desc.ExperimentalReason,
	}
}
