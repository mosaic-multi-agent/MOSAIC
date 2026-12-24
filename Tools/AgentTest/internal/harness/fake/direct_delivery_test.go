package fake_test

// The scripted adapter's wire shapes for direct delivery: what it reads from a
// pre call, how it carries a reply, and how a script is handed to the stand-in.

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
)

func TestTranslateCall_PreCarriesArtifactsFlagAndRunID(t *testing.T) {
	native := []byte(`{"phase":"pre","tool":"dispatch","agent":"Worker","token":"t1",
		"agent_instance_id":"Worker#1","run_id":"r1","task_description":"do it",
		"input_artifacts":["in.md"],"output_artifacts":["out.md"],"human_in_the_loop":true}`)

	call, err := fake.New(fake.Options{}).TranslateCall(domain.PhasePre, native)

	if err != nil {
		t.Fatalf("TranslateCall: %v", err)
	}
	m := call.Message
	if m.RunID != "r1" || !m.HumanInTheLoop {
		t.Errorf("message = %+v, want run id r1 and human in the loop", m)
	}
	if !reflect.DeepEqual(m.InputArtifacts, []string{"in.md"}) || !reflect.DeepEqual(m.OutputArtifacts, []string{"out.md"}) {
		t.Errorf("artifacts = %v / %v, want [in.md] / [out.md]", m.InputArtifacts, m.OutputArtifacts)
	}
}

func TestTranslateCall_ReleaseAndDispatchFailedNeedOnlyTheToken(t *testing.T) {
	a := fake.New(fake.Options{})
	cases := map[domain.InterceptionPhase]json.RawMessage{
		domain.PhaseRelease:        nativeRelease("t1"),
		domain.PhaseDispatchFailed: nativeDispatchFailed("t1", "rejected"),
	}
	for phase, native := range cases {
		t.Run(string(phase), func(t *testing.T) {
			call, err := a.TranslateCall(phase, native)
			if err != nil {
				t.Fatalf("TranslateCall: %v", err)
			}
			if call.Phase != phase || call.CorrelationToken != "t1" {
				t.Errorf("call = phase %q token %q", call.Phase, call.CorrelationToken)
			}
		})
	}
}

func TestTranslateOutcome_DeliveryCarriesTheExactReplyInTheBody(t *testing.T) {
	const reply = "{ \"a\" : \"<&>\" }\n"

	native, err := fake.New(fake.Options{}).TranslateOutcome(
		domain.InterceptionOutcome{Kind: domain.OutcomeDeliver, Reply: reply, CorrelationToken: "t1"},
		domain.InterceptedCall{Phase: domain.PhaseRelease})

	if err != nil {
		t.Fatalf("TranslateOutcome: %v", err)
	}
	var w wireReply
	if err := json.Unmarshal(native, &w); err != nil {
		t.Fatalf("decoding reply: %v", err)
	}
	var body string
	if err := json.Unmarshal(w.Body, &body); err != nil {
		t.Fatalf("body %s is not a JSON string: %v", w.Body, err)
	}
	if w.Kind != "deliver" || body != reply {
		t.Errorf("kind %q body %q, want deliver of %q", w.Kind, body, reply)
	}
}

func TestSpawnPlan_CarriesTheScriptStepsOfADirectSubject(t *testing.T) {
	worker := domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "Worker"}
	a := fake.New(fake.Options{SubjectTurns: []fake.SubjectTurn{
		{Invoke: &worker, Label: "a", Background: true, HarnessFails: true,
			Message: &domain.TaskMessage{AgentInstanceID: "Worker#1", HumanInTheLoop: true,
				InputArtifacts: []string{"in.md"}}},
		{Collect: []string{"a"}},
	}})

	plan, err := a.SpawnPlan(context.Background(), domain.SubjectUnderTest{}, domain.Provisioning{})

	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}
	var steps []struct {
		Message      *domain.TaskMessage `json:"message"`
		Label        string              `json:"label"`
		Background   bool                `json:"background"`
		HarnessFails bool                `json:"harness_fails"`
		Collect      []string            `json:"collect"`
	}
	if err := json.Unmarshal(plan.Stdin, &steps); err != nil {
		t.Fatalf("decoding the script: %v", err)
	}
	if len(steps) != 2 {
		t.Fatalf("steps = %d, want 2", len(steps))
	}
	first := steps[0]
	if first.Label != "a" || !first.Background || !first.HarnessFails {
		t.Errorf("first step = %+v", first)
	}
	if first.Message == nil || !first.Message.HumanInTheLoop || !reflect.DeepEqual(first.Message.InputArtifacts, []string{"in.md"}) {
		t.Errorf("message = %+v", first.Message)
	}
	if !reflect.DeepEqual(steps[1].Collect, []string{"a"}) {
		t.Errorf("collect = %v, want [a]", steps[1].Collect)
	}
}
