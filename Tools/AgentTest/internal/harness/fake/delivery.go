package fake

// The scripted wire of direct delivery: the calls that name a dispatch by its
// token alone, and the reply carried in the body of a delivery.

import (
	"encoding/json"
	"fmt"

	"mosaic-agent-test/internal/domain"
)

// wireTokenCall is the native payload of a release or dispatch-failed call.
type wireTokenCall struct {
	Token string `json:"token"`
}

// translateTokenCall decodes a release or dispatch-failed payload.
func (a *Adapter) translateTokenCall(phase domain.InterceptionPhase, native []byte) (domain.InterceptedCall, error) {
	var w wireTokenCall
	if err := json.Unmarshal(native, &w); err != nil {
		return domain.InterceptedCall{}, fmt.Errorf("fake: malformed %s payload: %w", phase, err)
	}
	if w.Token == "" {
		return domain.InterceptedCall{}, fmt.Errorf("fake: %s payload missing token", phase)
	}
	return domain.InterceptedCall{
		Phase:            phase,
		CorrelationToken: w.Token,
		RawPayload:       native,
		Capabilities:     a.Capabilities(),
	}, nil
}

// replyBody is the body of the wire reply answering outcome: the reply text of a
// delivery as a JSON string, and nothing for every other outcome.
func replyBody(outcome domain.InterceptionOutcome) (json.RawMessage, error) {
	if outcome.Kind != domain.OutcomeDeliver {
		return nil, nil
	}
	body, err := json.Marshal(outcome.Reply)
	if err != nil {
		return nil, fmt.Errorf("fake: encode reply body: %w", err)
	}
	return body, nil
}
