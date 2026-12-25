package suite_test

// Tests that the concurrency bound holds while failed launches are run again,
// and the helpers for failed-launch evidence.

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suite"
)

// spawnFailedEvidence returns evidence that evaluate.Evaluate turns into
// VerdictFail with ReasonInfrastructure and DispositionSpawnFailed, matching
// what a real runner produces when the harness process exits non-zero.
func spawnFailedEvidence() domain.RunEvidence {
	return domain.RunEvidence{
		SubjectResult: domain.SubjectResult{
			Disposition: domain.DispositionSpawnFailed,
			ExitCode:    1,
			Stderr:      "harness: exec: exit status 1",
		},
	}
}

// deterministicRunID produces a run identity that encodes all three
// distinguishing fields so tests can verify no two attempts share an identity.
func deterministicRunID(testID string, runNumber, attempt int) string {
	return fmt.Sprintf("run-%s-rep%d-att%d", testID, runNumber, attempt)
}

// ---------------------------------------------------------------------------
// The MaxConcurrentRuns bound is respected while failed launches are repeated
// ---------------------------------------------------------------------------

// peakCountingRunner wraps a scriptedRunner and tracks the peak number of
// concurrent in-flight Run calls. Each Run call holds its slot for the
// entire duration of the underlying call.
type peakCountingRunner struct {
	inner   *scriptedRunner
	mu      sync.Mutex
	current int64
	peak    int64
}

func (r *peakCountingRunner) Run(ctx context.Context, key domain.RunKey, t preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	cur := atomic.AddInt64(&r.current, 1)
	defer atomic.AddInt64(&r.current, -1)

	r.mu.Lock()
	if cur > r.peak {
		r.peak = cur
	}
	r.mu.Unlock()

	return r.inner.Run(ctx, key, t, eval)
}

func (r *peakCountingRunner) peakInFlight() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int(r.peak)
}

var _ suite.TestRunner = (*peakCountingRunner)(nil)

// TestSuiteRun_ConcurrentRetries_BoundRespected verifies that the peak number
// of runs in flight stays within the bound while failed launches are repeated.
func TestSuiteRun_ConcurrentRetries_BoundRespected(t *testing.T) {
	const bound = 2

	base := newScriptedRunner()
	// Three repetitions, each spawn-failing once then passing.
	base.scriptFor("test-a",
		scriptedOutcome{evidence: spawnFailedEvidence()},
		scriptedOutcome{evidence: passingEvidence()},
		scriptedOutcome{evidence: spawnFailedEvidence()},
		scriptedOutcome{evidence: passingEvidence()},
		scriptedOutcome{evidence: spawnFailedEvidence()},
		scriptedOutcome{evidence: passingEvidence()},
	)
	counting := &peakCountingRunner{inner: base}

	s := suite.New(suite.Options{
		Runner:            counting,
		Clock:             newFakeClock(),
		MaxConcurrentRuns: bound,
		RunID:             deterministicRunID,
	})

	_, err := runSuite(t, s, context.Background(), buildPlan(resolvedTest("test-a", 3, 1.0)))
	if err != nil {
		t.Fatalf("Suite.Run returned an error: %v", err)
	}

	if peak := counting.peakInFlight(); peak > bound {
		t.Errorf("peak in-flight Run calls = %d, want <= %d — the MaxConcurrentRuns bound must be respected even when retries are in flight", peak, bound)
	}
}
