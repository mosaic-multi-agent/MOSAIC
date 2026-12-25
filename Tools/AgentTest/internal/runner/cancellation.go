package runner

import (
	"context"

	"mosaic-agent-test/internal/domain"
)

// cancelledByCaller reports whether res ended because the caller cancelled the
// run. A run that timed out, or that still delivered its own ending, was not.
func cancelledByCaller(ctx context.Context, res domain.SubjectResult) bool {
	if ctx.Err() == nil {
		return false
	}
	switch res.Disposition {
	case domain.DispositionTimedOut, domain.DispositionCompleted, domain.DispositionTurnLimit:
		return false
	}
	return true
}
