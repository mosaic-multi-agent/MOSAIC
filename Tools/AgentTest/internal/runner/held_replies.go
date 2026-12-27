package runner

// Replies still held when a run ended, taken from run state into the evidence.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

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
		if missing := dispatches.Missing(t.ReleaseWhen, all, s.Key.RunID); len(missing) > 0 {
			held.Awaiting = awaitedEvent(t.ReleaseWhen.Event, missing)
		}
		residue.Held = append(residue.Held, held)
	}
	return residue
}

// awaitedEvent names the event a held reply waits for and the dispatches that
// have to reach it.
func awaitedEvent(event domain.ReleaseEvent, awaited []domain.DispatchSelector) string {
	described := make([]string, len(awaited))
	for i, sel := range awaited {
		described[i] = dispatches.Describe(sel)
	}
	return fmt.Sprintf("%s to have %s", strings.Join(described, " and "), event)
}

// takeGivenUpReplies adds to the residue the replies the harness gave up
// waiting for, and returns the other faults, which are failures of the tool. A
// given-up fault that cannot be tied to a reply that waited for an event is one
// of those.
//
// The condition counts as unmet whatever run state says now: the plugin marks a
// fault only while the release program answered "wait", and the awaited
// dispatches may have started afterwards. The ones still missing are named, or
// all of them when none is missing any more.
func takeGivenUpReplies(d Deps, s domain.Sandbox, faults []harnessFault, residue *domain.StateResidue) []harnessFault {
	state, err := runstate.NewStore(s.ControlDir, d.Clock).Read()
	if err != nil {
		return faults
	}

	var others []harnessFault
	all := dispatches.FromTracked(state.Dispatches)
	for _, f := range faults {
		i := slices.IndexFunc(state.Dispatches, func(t domain.TrackedDispatch) bool {
			return f.Token != "" && t.CorrelationToken == f.Token
		})
		if !f.GaveUpWaiting || i < 0 || state.Dispatches[i].ReleaseWhen == nil {
			others = append(others, f)
			continue
		}
		t := state.Dispatches[i]
		awaited := dispatches.Missing(t.ReleaseWhen, all, s.Key.RunID)
		if len(awaited) == 0 {
			awaited = t.ReleaseWhen.Dispatches
		}
		holdGivenUp(residue, domain.HeldReply{
			Seq:      t.Seq,
			Identity: t.Identity,
			Awaiting: awaitedEvent(t.ReleaseWhen.Event, awaited),
			GivenUp:  true,
		})
	}
	return others
}

// holdGivenUp puts held into the residue, which lists a dispatch at most once.
func holdGivenUp(residue *domain.StateResidue, held domain.HeldReply) {
	i, found := slices.BinarySearchFunc(residue.Held, held.Seq,
		func(h domain.HeldReply, seq int) int { return cmp.Compare(h.Seq, seq) })
	if found {
		residue.Held[i] = held
		return
	}
	residue.Held = slices.Insert(residue.Held, i, held)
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
