package registry

import (
	"fmt"
	"strings"

	"mosaic-deploy/internal/domain"
)

// HarnessNotFoundError is the Resolve error for an id no harness has. It tells the user why the
// harness they named may be missing. errors.Is reports ErrHarnessNotFound, and also
// ErrExternalNotPermitted when ID is the folder name of a module that is not allowed.
type HarnessNotFoundError struct {
	ID          string
	Unavailable []domain.HarnessRef // unavailable external modules, in List order
}

// Error implements error.
func (e *HarnessNotFoundError) Error() string {
	msg := fmt.Sprintf("%v: %q", ErrHarnessNotFound, e.ID)
	if len(e.Unavailable) == 0 {
		return msg
	}
	modules := make([]string, len(e.Unavailable))
	for i, ref := range e.Unavailable {
		modules[i] = ref.DisplayName + ": " + ref.UnusableReason
	}
	return msg + "; unavailable external modules: " + strings.Join(modules, "; ")
}

// Unwrap returns the sentinel errors the value matches.
func (e *HarnessNotFoundError) Unwrap() []error {
	for _, ref := range e.Unavailable {
		if ref.DisplayName == e.ID && ref.UnusableReason == notAllowedReason {
			return []error{ErrHarnessNotFound, ErrExternalNotPermitted}
		}
	}
	return []error{ErrHarnessNotFound}
}
