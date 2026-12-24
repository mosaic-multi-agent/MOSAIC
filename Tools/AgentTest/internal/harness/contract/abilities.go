package contract

// The four abilities a harness adapter needs for direct delivery: supply the
// reply, link it to its dispatch, choose the moment of release, and detect that
// the plugin is not active. Each check returns its verdict as an error, so the
// suite's own tests can drive deliberately broken doubles.

import (
	"encoding/json"
	"fmt"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// runAbilities wires the ability checks into Run. Every adapter must pass all
// four, whatever it declares.
func runAbilities(t *testing.T, cfg Config) {
	t.Helper()

	checks := []struct {
		name  string
		check func(*testing.T, Config) error
	}{
		{"ReplySupply", CheckReplySupply},
		{"ReplyLinking", CheckReplyLinking},
		{"ReleaseControl", CheckReleaseControl},
		{"PluginDetection", CheckPluginDetection},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			if err := c.check(t, cfg); err != nil {
				t.Error(err)
			}
		})
	}
}

// acceptedDispatch is one dispatch taken through its pre call.
type acceptedDispatch struct {
	agent  string
	token  string // the token the adapter reported on the pre call
	native string // the token planted in the native payloads
}

// acceptDispatch drives the pre call of one dispatch and answers it "accept".
func acceptDispatch(t *testing.T, cfg Config, adapter domain.HarnessAdapter, agent, instance string) (acceptedDispatch, error) {
	t.Helper()

	planted := randomToken(t)
	id := domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: agent}
	msg := domain.TaskMessage{
		AgentInstanceID: instance,
		TaskDescription: "do the work",
		InputArtifacts:  []string{},
		OutputArtifacts: []string{},
	}
	call, err := adapter.TranslateCall(domain.PhasePre, cfg.NativePre(id, msg, planted))
	if err != nil {
		return acceptedDispatch{}, fmt.Errorf("pre call: %w", err)
	}
	if call.CorrelationToken == "" {
		return acceptedDispatch{}, fmt.Errorf("pre call of %s carries no correlation token", instance)
	}
	_, err = adapter.TranslateOutcome(domain.InterceptionOutcome{
		Kind: domain.OutcomeAccept, CorrelationToken: call.CorrelationToken,
	}, call)
	if err != nil {
		return acceptedDispatch{}, fmt.Errorf("answering accept: %w", err)
	}
	return acceptedDispatch{agent: agent, token: call.CorrelationToken, native: planted}, nil
}

// answerRelease drives the release call of d, answers it with outcome and
// returns what the harness observes.
func answerRelease(t *testing.T, cfg Config, adapter domain.HarnessAdapter, d acceptedDispatch,
	outcome domain.InterceptionOutcome) (ObservedEffect, error) {
	t.Helper()

	if cfg.NativeRelease == nil {
		return ObservedEffect{}, fmt.Errorf("Config.NativeRelease is nil, so a release call cannot be driven")
	}
	call, err := adapter.TranslateCall(domain.PhaseRelease, []byte(cfg.NativeRelease(d.native)))
	if err != nil {
		return ObservedEffect{}, fmt.Errorf("release call: %w", err)
	}
	if call.Phase != domain.PhaseRelease {
		return ObservedEffect{}, fmt.Errorf("release call translated as phase %q", call.Phase)
	}
	if call.CorrelationToken != d.token {
		return ObservedEffect{}, fmt.Errorf("release call carries token %q, its pre call carried %q",
			call.CorrelationToken, d.token)
	}
	outcome.CorrelationToken = call.CorrelationToken
	native, err := adapter.TranslateOutcome(outcome, call)
	if err != nil {
		return ObservedEffect{}, fmt.Errorf("answering the release call: %w", err)
	}
	return cfg.Observe(t, json.RawMessage(native)), nil
}

func deliverOutcome(reply string) domain.InterceptionOutcome {
	return domain.InterceptionOutcome{Kind: domain.OutcomeDeliver, Reply: reply}
}

// expectDelivery releases d with reply and requires the harness to see exactly
// that text.
func expectDelivery(t *testing.T, cfg Config, adapter domain.HarnessAdapter, d acceptedDispatch, reply string) error {
	t.Helper()

	got, err := answerRelease(t, cfg, adapter, d, deliverOutcome(reply))
	if err != nil {
		return err
	}
	if got.Kind != domain.OutcomeDeliver {
		return fmt.Errorf("delivery for %s observed as %q", d.agent, got.Kind)
	}
	if got.Reply != reply {
		return fmt.Errorf("delivery for %s observed reply %q, want %q", d.agent, got.Reply, reply)
	}
	if got.CorrelationToken != "" && got.CorrelationToken != d.token {
		return fmt.Errorf("delivery for %s observed token %q, want %q", d.agent, got.CorrelationToken, d.token)
	}
	return nil
}
