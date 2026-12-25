package suite

// What the end of a run means: no result, a repeat, or a finished repetition
// that is handed over and then shown.

import (
	"errors"
	"fmt"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

func (sch *scheduler) handle(run finishedRun) {
	sch.running--
	t, r := run.test, run.rep

	if sch.cancelled(run) {
		sch.drop(t, r, run.key, "")
		t.requeue(r)
		return
	}

	saved := sch.keepOutput(run)

	if evaluate.IsFailedLaunch(run.result) {
		sch.countFailedLaunch(run.result)
		sch.drop(t, r, run.key, evaluate.LaunchFailureMessage(run.result))
		// A failed launch does not use up the repeat of an earlier fault.
		r.repeatPending = len(r.attempts) > 0
		t.requeue(r)
		if sch.block != nil && !sch.gaveUp && sch.running == 0 {
			sch.emitBlockStatus()
		}
		return
	}
	sch.failStreak = 0
	// Only the try of a block ends it, not a run that was already in progress.
	blockEnded := sch.block != nil && sch.block.trying
	if blockEnded {
		sch.block = nil
	}
	if run.warmUp {
		sch.warm = true
	}
	if !saved {
		sch.drop(t, r, run.key, "")
		t.requeue(r)
		return
	}

	// A fault during the run is repeated once. A runner error is not.
	repeat := run.err == nil && len(r.attempts) < StateIntegrityRetries && evaluate.NeedsRetry(run.result)
	r.attempts = append(r.attempts, run.result)
	if repeat {
		r.repeatPending = true
		r.faultKey = run.key
		t.requeue(r)
		// The repeat sends no event of its own that would end the block.
		if blockEnded {
			sch.emitBlockStatus()
		}
		return
	}
	sch.finish(t, r)
}

// cancelled reports whether the run ended because the suite was stopped at
// once, so that it is neither a result nor a failed launch.
func (sch *scheduler) cancelled(run finishedRun) bool {
	if sch.ctx.Err() == nil {
		return false
	}
	var launched *domain.SubjectLaunchedError
	return run.result.SubjectResult.Cancelled || (run.err != nil && !errors.As(run.err, &launched))
}

func (sch *scheduler) countFailedLaunch(result domain.TestResult) {
	sch.lastFailure = evaluate.LaunchFailureMessage(result)
	if b := sch.block; b != nil {
		b.message = sch.lastFailure
		if b.trying {
			sch.failedTry()
		}
		return
	}
	sch.failStreak++
	if sch.failStreak >= sch.settings.FailedLaunches {
		sch.startBlock(sch.lastFailure)
	}
}

// keepOutput hands over the output of a failed launch or a timed-out run and
// reports whether nothing was lost.
func (sch *scheduler) keepOutput(run finishedRun) bool {
	if sch.opts.Recorder == nil {
		return true
	}
	sr := run.result.SubjectResult
	output := domain.RunOutput{
		Key:      run.key,
		ExitCode: sr.ExitCode,
		Stdout:   sr.RawOutput,
		Stderr:   sr.Stderr,
		EndedAt:  sch.opts.Clock.Now(),
	}
	switch {
	case evaluate.IsFailedLaunch(run.result):
		output.Kind = domain.OutputFailedLaunch
		output.Message = evaluate.LaunchFailureMessage(run.result)
	case sr.Disposition == domain.DispositionTimedOut:
		output.Kind = domain.OutputTimeout
	default:
		return true
	}
	if err := sch.opts.Recorder.SaveOutput(output); err != nil {
		sch.failSave(fmt.Errorf("saving run output of %s repetition %d: %w",
			run.key.TestName, run.key.RunNumber, err))
		return false
	}
	return true
}

func (sch *scheduler) failSave(err error) {
	if sch.saveErr == nil {
		sch.saveErr = err
	}
}

// drop reports that the run key ended without a result.
func (sch *scheduler) drop(t *testRun, r *repetition, key domain.RunKey, launchFailure string) {
	r.announced = false
	r.repeatPending = false
	emitSafe(sch.opts.Progress, domain.ProgressEvent{
		Kind:          domain.ProgressRunDropped,
		At:            sch.opts.Clock.Now(),
		TestID:        t.rt.Definition.Name,
		Repetition:    r.number,
		Repetitions:   t.planned,
		LaunchFailure: launchFailure,
		Run:           key,
		Block:         sch.blockStatus(),
	})
}

// finish hands over the finished repetition and only then shows it as
// finished.
func (sch *scheduler) finish(t *testRun, r *repetition) {
	final := r.attempts[len(r.attempts)-1]
	done := domain.RepetitionResult{
		TestID:     t.rt.Definition.Name,
		Number:     r.number,
		Attempts:   r.attempts,
		FinishedAt: sch.opts.Clock.Now(),
	}
	if sch.opts.Recorder != nil {
		if err := sch.opts.Recorder.SaveRepetition(done); err != nil {
			sch.failSave(fmt.Errorf("saving %s repetition %d: %w", done.TestID, done.Number, err))
			sch.drop(t, r, final.Key, "")
			r.attempts = nil
			t.requeue(r)
			return
		}
	}
	sch.finished = append(sch.finished, done)
	emitSafe(sch.opts.Progress, domain.ProgressEvent{
		Kind:             domain.ProgressTestFinished,
		At:               sch.opts.Clock.Now(),
		TestID:           done.TestID,
		Repetition:       r.number,
		Repetitions:      t.planned,
		Verdict:          final.Verdict,
		Duration:         final.Duration,
		Cost:             final.Cost,
		FailedAssertions: failedAssertionNames(final.Assertions),
		Run:              final.Key,
		Block:            sch.blockStatus(),
	})
}

// failedAssertionNames names the classes of assertions that failed, for the
// ProgressTestFinished event.
func failedAssertionNames(assertions []domain.AssertionResult) []string {
	var out []string
	for _, a := range assertions {
		if a.Outcome == domain.AssertionFail {
			out = append(out, string(a.Class))
		}
	}
	return out
}
