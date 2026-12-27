package dispatches

// Whether the events a held reply waits for have happened.

import "mosaic-agent-test/internal/domain"

// FromTracked lists the tracked dispatches of run state. Delivered, failed and
// refused dispatches are finished.
func FromTracked(tracked []domain.TrackedDispatch) []Dispatch {
	out := make([]Dispatch, len(tracked))
	for i, t := range tracked {
		out[i] = Dispatch{
			Seq:        t.Seq,
			Identity:   t.Identity,
			Message:    t.Message,
			StartedAt:  t.StartedAt,
			Finished:   t.State != domain.DispatchWaiting,
			FinishedAt: t.FinishedAt,
			Refused:    t.State == domain.DispatchRefused,
		}
	}
	return out
}

// Missing returns the awaited dispatches that have not reached the state cond
// asks for, in declared order. It is empty for a nil cond.
func Missing(cond *domain.ReleaseCondition, all []Dispatch, runID string) []domain.DispatchSelector {
	if cond == nil {
		return nil
	}
	var missing []domain.DispatchSelector
	for _, sel := range cond.Dispatches {
		if !reached(sel, cond.Event, all, runID) {
			missing = append(missing, sel)
		}
	}
	return missing
}

// Released reports whether cond allows a reply to be released: nothing is
// missing. No condition always does.
func Released(cond *domain.ReleaseCondition, all []Dispatch, runID string) bool {
	return len(Missing(cond, all, runID)) == 0
}

// reached reports whether the awaited dispatch has had the event. A selector
// without a match number means the first fitting dispatch, because a later
// second one cannot be known yet.
func reached(sel domain.DispatchSelector, event domain.ReleaseEvent, all []Dispatch, runID string) bool {
	sel.Match = max(sel.Match, 1)
	found := Find(sel, all, runID)
	if found.Status != Found {
		return false
	}
	return event == domain.ReleaseOnStarted || found.Dispatch.Finished
}
