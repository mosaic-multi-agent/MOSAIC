package fake

import (
	"encoding/json"

	"mosaic-agent-test/internal/domain"
)

// SubjectTurn is one step of the scripted subject. Exactly one of Invoke,
// Collect and Result is set.
type SubjectTurn struct {
	Invoke *domain.CollaboratorIdentity
	Result *domain.SubjectResult

	Message      *domain.TaskMessage // message of Invoke; {run_id} is expanded
	Label        string              // names this dispatch for Collect
	Background   bool                // go on without waiting for the reply
	HarnessFails bool                // the harness rejects it after acceptance
	Collect      []string            // labels to request until all are delivered
}

// subjectTurnWire is this package's own private wire shape for the script a
// scripted stand-in subject replays, carried in the SpawnPlan's Stdin.
type subjectTurnWire struct {
	Invoke *domain.CollaboratorIdentity `json:"invoke,omitempty"`
	Result *subjectResultWire           `json:"result,omitempty"`

	Message      *domain.TaskMessage `json:"message,omitempty"`
	Label        string              `json:"label,omitempty"`
	Background   bool                `json:"background,omitempty"`
	HarnessFails bool                `json:"harness_fails,omitempty"`
	Collect      []string            `json:"collect,omitempty"`
}

type subjectResultWire struct {
	ProtocolMessage string `json:"protocol_message"`
	Disposition     string `json:"disposition"`
	ExitCode        int    `json:"exit_code"`
}

// encodeSubjectTurns renders the script in its wire shape.
func encodeSubjectTurns(turns []SubjectTurn) ([]byte, error) {
	wire := make([]subjectTurnWire, 0, len(turns))
	for _, st := range turns {
		w := subjectTurnWire{
			Message:      st.Message,
			Label:        st.Label,
			Background:   st.Background,
			HarnessFails: st.HarnessFails,
			Collect:      st.Collect,
		}
		if st.Invoke != nil {
			id := *st.Invoke
			w.Invoke = &id
		}
		if st.Result != nil {
			w.Result = &subjectResultWire{
				ProtocolMessage: st.Result.ProtocolMessage,
				Disposition:     string(st.Result.Disposition),
				ExitCode:        st.Result.ExitCode,
			}
		}
		wire = append(wire, w)
	}
	return json.Marshal(wire)
}
