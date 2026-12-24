package runner

// Replies still held when a run ended, taken from run state into the evidence.

import (
	"fmt"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

// heldResidue reports the replies of the dispatches still waiting in run state.
func heldResidue(d Deps, s domain.Sandbox) domain.StateResidue {
	state, err := runstate.NewStore(s.ControlDir, d.Clock).Read()
	if err != nil {
		return domain.StateResidue{Unreadable: err.Error()}
	}

	var residue domain.StateResidue
	all := dispatches.FromTracked(state.Dispatches)
	for _, t := range state.Dispatches {
		if t.State != domain.DispatchWaiting {
			continue
		}
		held := domain.HeldReply{Seq: t.Seq, Identity: t.Identity}
		if !dispatches.Released(t.ReleaseWhen, all, s.Key.RunID) {
			held.Awaiting = fmt.Sprintf("%s to have %s",
				dispatches.Describe(t.ReleaseWhen.Dispatch), t.ReleaseWhen.Event)
		}
		residue.Held = append(residue.Held, held)
	}
	return residue
}

// recordUncollectedReplies records, for a run that ended normally, each reply
// that waited for nothing and still was never delivered: the tool failed to
// deliver it, which is not a mistake of the subject. It returns the subject
// result of the snapshot, marked as a failure of the tool when one was found.
func recordUncollectedReplies(d Deps, req Request, snap *Snapshot) domain.SubjectResult {
	if snap.SubjectResult.Disposition != domain.DispositionCompleted || snap.SubjectResult.ExitCode != 0 {
		return snap.SubjectResult
	}
	for _, h := range snap.Residue.Held {
		if h.Awaiting != "" {
			continue
		}
		snap.Records = append(snap.Records, domain.LogRecord{
			Kind:      domain.RecordRun,
			Event:     domain.RunEventInfrastructureFault,
			TestID:    req.Test.Definition.Name,
			RunNumber: req.Key.RunNumber,
			Timestamp: d.Clock.Now(),
			Seq:       h.Seq,
			Detail: fmt.Sprintf("the reply to dispatch %d (%s) was never collected",
				h.Seq, h.Identity.Key()),
		})
		snap.SubjectResult.Disposition = domain.DispositionInfrastructureStop
	}
	return snap.SubjectResult
}
