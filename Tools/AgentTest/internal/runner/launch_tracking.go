package runner

// Whether the subject was launched decides what a later error claims: only an
// error marked as *domain.SubjectLaunchedError says the subject ran.

import (
	"context"
	"errors"
	"fmt"

	"mosaic-agent-test/internal/domain"
)

// launchTracker is a SubjectLauncher that records whether the subject was
// launched. A panic escaping the wrapped launcher is no evidence of a launch.
//
// launched is written on the goroutine that calls Launch and must be read only
// after that call's outcome has been received.
type launchTracker struct {
	inner    domain.SubjectLauncher
	launched bool
}

// Launch implements domain.SubjectLauncher.
func (t *launchTracker) Launch(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
	res, err := t.inner.Launch(ctx, plan)
	var marked *domain.SubjectLaunchedError
	t.launched = err == nil || errors.As(err, &marked)
	return res, err
}

// recoveredPanicError is the error Run returns for a recovered panic.
func recoveredPanicError(recovered any, launched bool) error {
	err := fmt.Errorf("runner: recovered panic: %v", recovered)
	if launched {
		return &domain.SubjectLaunchedError{Err: err}
	}
	return err
}
