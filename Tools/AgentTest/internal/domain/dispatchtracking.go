package domain

import "time"

// DispatchState is where a tracked dispatch stands.
type DispatchState string

const (
	DispatchWaiting   DispatchState = "waiting"
	DispatchDelivered DispatchState = "delivered"
	DispatchFailed    DispatchState = "failed"
	DispatchRefused   DispatchState = "refused"
)

// TrackedDispatch is one numbered dispatch whose reply the tool delivers itself.
type TrackedDispatch struct {
	Seq              int                  `json:"seq"`
	CorrelationToken string               `json:"token"`
	Identity         CollaboratorIdentity `json:"identity"`
	Message          TaskMessage          `json:"message"` // without Raw
	State            DispatchState        `json:"state"`
	StartedAt        time.Time            `json:"started_at"`
	FinishedAt       time.Time            `json:"finished_at"` // zero while waiting
	Reply            string               `json:"reply,omitempty"`
	ReleaseWhen      *ReleaseCondition    `json:"release_when,omitempty"`
}

// DispatchSettlement moves a waiting dispatch to a final state.
type DispatchSettlement struct {
	CorrelationToken string
	State            DispatchState
	At               time.Time
}

// FinishKind names how a directly delivered dispatch finished.
type FinishKind string

const (
	FinishDelivered     FinishKind = "delivered"
	FinishHarnessFailed FinishKind = "harness_failed"
)

// RunEventInfrastructureFault reports a fault of the tool itself. The cause is
// in the record's Detail.
const RunEventInfrastructureFault RunEventKind = "infrastructure_fault"

// InfrastructureFault describes one fault of the tool itself.
type InfrastructureFault struct {
	CorrelationToken string // empty when not known
	Seq              int    // zero when not known
	Cause            string // never empty
}

// applyDispatches returns the tracked dispatches after d, leaving current
// unmodified.
func applyDispatches(current []TrackedDispatch, d StateDelta) []TrackedDispatch {
	if len(d.TrackDispatches) == 0 && len(d.SettleDispatches) == 0 {
		return current
	}
	next := append(append([]TrackedDispatch(nil), current...), d.TrackDispatches...)
	for _, settlement := range d.SettleDispatches {
		for i := range next {
			if next[i].CorrelationToken == settlement.CorrelationToken && next[i].State == DispatchWaiting {
				next[i].State = settlement.State
				next[i].FinishedAt = settlement.At
			}
		}
	}
	return next
}
