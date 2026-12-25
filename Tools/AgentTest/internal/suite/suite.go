// Package suite owns suite-level orchestration: scheduling a suite's tests
// in deterministic order, running each test's declared repetitions,
// delegating per-repetition evaluation and pass-rate aggregation to the
// verdict engine, and applying the repeat rules for runs without a result.
// It is the sole producer of the progress-event stream.
package suite

import (
	"context"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
)

// TestRunner is the per-attempt use case, behind an interface so the suite's
// scheduling, repetition and retry rules are testable without a sandbox.
// Implemented by internal/runner.
//
// Run owns the whole life of one attempt's sandbox: it creates it, runs the
// subject in it, calls eval with the gathered evidence while the sandbox is
// still on disk, and only then tears down — so the retention decision can
// account for the verdict eval produced. The caller never triggers teardown
// and therefore cannot forget to.
//
// eval is called at most once, and exactly once on every path where evidence
// was gathered. It is called synchronously on Run's own goroutine, before
// teardown and while the sandbox is still on disk, and it completes before
// the Run call that invoked it returns.
//
// What changed, and what a caller may no longer assume: under a bound above
// one, many Run calls execute on many goroutines at once, so one caller's
// eval closure may be entered concurrently with other entries of itself. A
// closure that emits progress or accumulates state must be safe for
// concurrent use. What remains guaranteed is per-call, not global: this
// call's eval finishes before this call returns, and this call's sandbox is
// intact throughout it.
//
// A nil eval means "no verdict is wanted": the attempt still runs and still
// tears down, the retention decision falls back to the launch-failure signal
// alone, and the returned TestResult is zero-valued. Only test doubles that
// do not exercise evaluation pass nil; the composition root never does.
//
// The returned TestResult is eval's own return value with one field resolved
// by Run after teardown: RetainedSandboxPath, which is only knowable once the
// retention decision has been carried out. Run is the single place that value
// is resolved onto the result.
//
// The error return reports a fault of the tool or a subject that could not be
// started. Teardown has still run when it is returned. An error that is a
// *domain.SubjectLaunchedError occurred after the subject was launched; eval
// may then have been called, and the result is what it returned, or zero. Any
// other error claims no launch, although eval may still have been called for a
// subject that could not be started.
type TestRunner interface {
	Run(ctx context.Context, key domain.RunKey, t preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error)
}

// Suite runs a validated plan and renders the single result model both
// renderers and both frontends consume. A Suite runs once.
type Suite struct {
	opts Options
	end  End
}

// New constructs a Suite bound to o.
func New(o Options) *Suite {
	return &Suite{opts: o}
}

// StateIntegrityRetries is fixed at one by design. A run with a fault of the
// tool during the run (such as a lock reclaim) may rest on lost or absent
// subject state, so it is evidence about the tool rather than about the
// subject: it is repeated once and excluded from the pass-rate denominator.
// Letting the tool's own faults count against the subject would stop the
// aggregate measuring the subject at all.
const StateIntegrityRetries = 1

// emitTimeout bounds how long the suite waits for one progress event to be
// delivered before moving on to the next lifecycle point. A well-behaved
// sink delivers in microseconds, so the bound is invisible in practice and
// event order is preserved; a sink that is slow, permanently blocking or
// panics simply loses that one event without holding up the suite or
// changing any verdict — a display problem is not a test result.
const emitTimeout = 200 * time.Millisecond

// emitSafe delivers ev to sink on its own goroutine so a slow, blocking or
// failing sink can neither stall nor fail the suite. The caller waits only
// up to emitTimeout for delivery to complete.
func emitSafe(sink domain.ProgressSink, ev domain.ProgressEvent) {
	if sink == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer func() {
			recover()
			close(done)
		}()
		sink.Emit(ev)
	}()
	select {
	case <-done:
	case <-time.After(emitTimeout):
	}
}

// Run executes a validated plan and returns the single result model both
// renderers and both frontends consume. The report covers the repetitions of
// Options.Done and the ones finished now; it is partial when some are missing.
// How the run ended is available from End. The error is nil unless the subject
// check or saving failed.
//
// Tests execute one at a time in plan order: the next test starts only when
// the current one has no repetition left to do. One run goes alone when a test
// starts, when a suite continues and after a pause that held back a run; runs
// go in parallel, bounded by Options.MaxConcurrentRuns, once such a run was not
// a failed launch.
//
// Launches that keep failing start a block: no normal run starts, single tries
// follow after growing waits, and the suite goes on once a try is no failed
// launch, or ends as blocked after the last one.
//
// Run returns only after every run it started has returned.
func (s *Suite) Run(ctx context.Context, p preflight.Plan) (report.Result, error) {
	clock := s.opts.Clock
	started := s.opts.StartedAt
	if started.IsZero() {
		started = clock.Now()
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if c := s.opts.Control; c != nil {
		go func() {
			select {
			case <-c.stop:
				cancel()
			case <-runCtx.Done():
			}
		}()
	}

	sch := newScheduler(s.opts, runCtx, p)

	emitSafe(s.opts.Progress, domain.ProgressEvent{
		Kind:       domain.ProgressSuiteStarted,
		At:         clock.Now(),
		SuiteID:    p.Suite.ID,
		TotalTests: len(p.Tests),
		TotalRuns:  p.TotalRuns(),
		DoneRuns:   sch.doneEarlier(),
	})

	sch.runAll()
	s.end = sch.ending()

	result := BuildReport(ReportInput{
		SuiteID:       p.Suite.ID,
		SavedSuiteID:  s.opts.SavedSuiteID,
		CatalogFolder: p.CatalogFolder,
		ToolVersion:   s.opts.ToolVersion,
		StartedAt:     started,
		Tests:         reportTests(p),
		Repetitions:   sch.repetitionsDone(),
	})

	emitSafe(s.opts.Progress, domain.ProgressEvent{
		Kind:         domain.ProgressSuiteFinished,
		At:           clock.Now(),
		Counts:       result.Counts,
		TotalCost:    result.TotalCost,
		ModelVerdict: result.ModelVerdict,
		ModelLabel:   result.ModelLabel,
	})

	return result, s.end.Err
}

// policyOf is the repetition policy of rt, with its defaults applied.
func policyOf(rt preflight.ResolvedTest) domain.RepetitionPolicy {
	policy := domain.RepetitionPolicy{Repetitions: 1, PassRate: 1.0}
	if rt.Settings.Repetitions != nil {
		policy.Repetitions = *rt.Settings.Repetitions
	}
	if rt.Settings.PassRate != nil {
		policy.PassRate = *rt.Settings.PassRate
	}
	return policy
}

func reportTests(p preflight.Plan) []ReportTest {
	tests := make([]ReportTest, len(p.Tests))
	for i, rt := range p.Tests {
		tests[i] = ReportTest{
			ID:          rt.Definition.Name,
			NumericID:   rt.Definition.NumericID,
			Description: rt.Definition.Description,
			Layer:       rt.Definition.Layer,
			Policy:      policyOf(rt),
		}
	}
	return tests
}
