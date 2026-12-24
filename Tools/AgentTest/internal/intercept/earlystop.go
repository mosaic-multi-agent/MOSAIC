// Early stop: with a threshold of N, the run stops when dispatches 1 to N have
// all finished, in whatever order.
package intercept

import "mosaic-agent-test/internal/domain"

// finishDispatch marks dispatch seq as finished on d and signals the early stop
// when that completes dispatches 1 to the threshold. A dispatch above the
// threshold, or one finished before, cannot complete the set by itself.
func finishDispatch(in Input, d *Decision, seq int) {
	d.Delta.FinishSeqs = append(d.Delta.FinishSeqs, seq)

	finished := in.State.Apply(domain.StateDelta{FinishSeqs: d.Delta.FinishSeqs})
	if finished.FinishedThrough(in.State.EarlyExitThreshold) {
		stopRun(in, d)
	}
}

// stopRun signals the early stop on d, unless the run has already been stopped.
func stopRun(in Input, d *Decision) {
	if in.State.EarlyExitTriggered {
		return
	}
	d.TerminateSubject = true
	d.Delta.SetEarlyExitTriggered = true
	d.Records = append(d.Records, domain.LogRecord{
		Kind:      domain.RecordRun,
		TestID:    in.State.TestID,
		RunNumber: in.State.RunNumber,
		Timestamp: in.Now,
		Event:     domain.RunEventEarlyExitTriggered,
	})
}
