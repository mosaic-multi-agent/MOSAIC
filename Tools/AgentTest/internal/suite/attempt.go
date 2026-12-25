package suite

// Running one run: its identity, its start event, the evaluation inside the
// runner and the containment of a panic.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
)

// finishedRun is what a run's goroutine reports back to the scheduler.
type finishedRun struct {
	test   *testRun
	rep    *repetition
	warmUp bool
	key    domain.RunKey
	result domain.TestResult
	err    error // the runner's error, already recorded in result
}

// start begins one run of r on its own goroutine.
func (sch *scheduler) start(t *testRun, r *repetition, warmUp bool) {
	testID := t.rt.Definition.Name
	key := domain.RunKey{RunID: sch.runID(testID, r.number, r.runs), TestName: testID, RunNumber: r.number}
	r.runs++
	r.repeatPending = false
	announce := !r.announced
	r.announced = true
	sch.running++

	run := finishedRun{test: t, rep: r, warmUp: warmUp, key: key}
	block := sch.blockStatus() // read here: the scheduler goroutine owns it
	go func() {
		// A panic must not take down the process or the other runs.
		defer func() {
			if p := recover(); p != nil {
				run.result = notStartedResult(key, fmt.Sprintf("runner panicked: %v", p))
				run.err = fmt.Errorf("runner panicked: %v", p)
			}
			sch.results <- run
		}()
		if announce {
			emitSafe(sch.opts.Progress, domain.ProgressEvent{
				Kind:        domain.ProgressTestStarted,
				At:          sch.opts.Clock.Now(),
				TestID:      testID,
				Repetition:  run.rep.number,
				Repetitions: t.planned,
				Run:         key,
				Block:       block,
			})
		}
		run.result, run.err = sch.opts.Runner.Run(sch.ctx, key, t.rt, sch.evaluator(key))
		if run.err != nil {
			// The runner's error must never be discarded in favor of a result
			// that reads as a pass.
			run.result = recordRunnerError(key, run.result, run.err)
		}
	}()
}

// evaluator emits the invocation events of key's run and evaluates it. The
// runner calls it before teardown, possibly beside the evaluators of other
// runs.
func (sch *scheduler) evaluator(key domain.RunKey) domain.AttemptEvaluator {
	sink, clock := sch.opts.Progress, sch.opts.Clock
	return func(ev domain.RunEvidence) domain.TestResult {
		ev.Key = key
		for _, rec := range ev.Records {
			if rec.Kind != domain.RecordStart {
				continue
			}
			emitSafe(sink, domain.ProgressEvent{
				Kind:     domain.ProgressInvocation,
				At:       clock.Now(),
				Seq:      rec.Seq,
				Identity: rec.Identity,
				Outcome:  rec.Outcome,
				Run:      key,
			})
		}
		return evaluate.Evaluate(ev)
	}
}

func (sch *scheduler) runID(testID string, runNumber, attempt int) string {
	if sch.opts.RunID != nil {
		return sch.opts.RunID(testID, runNumber, attempt)
	}
	return defaultRunID(sch.opts.Clock, testID, runNumber, attempt)
}

// defaultRunID is the package's own run-identity generator, used whenever
// Options.RunID is left nil. It produces an id in the shape
// domain.FormatRunID renders: the instant comes from clock, so the id is
// deterministic under an injected clock, and the four-hex-digit suffix is a
// hash of (instant, testID, runNumber, attempt). The tuple separates the runs
// of one session, even under a clock that has not advanced between them. The
// full-precision instant separates sessions: a continued suite starts its
// attempt numbers at 0 again, possibly within the same second.
func defaultRunID(clock domain.Clock, testID string, runNumber, attempt int) string {
	now := clock.Now()
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d-%s-%d-%d", now.UnixNano(), testID, runNumber, attempt)))
	suffix := hex.EncodeToString(sum[:2])
	return domain.FormatRunID(now, suffix)
}
