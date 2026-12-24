package dispatches

// Whether the event a held reply waits for has happened.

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

// Released reports whether cond allows a reply to be released. No condition
// always does. A selector without a match number means the first fitting
// dispatch, because a later second one cannot be known yet.
func Released(cond *domain.ReleaseCondition, all []Dispatch, runID string) bool {
	if cond == nil {
		return true
	}
	sel := cond.Dispatch
	sel.Match = max(sel.Match, 1)
	found := Find(sel, all, runID)
	if found.Status != Found {
		return false
	}
	return cond.Event == domain.ReleaseOnStarted || found.Dispatch.Finished
}
