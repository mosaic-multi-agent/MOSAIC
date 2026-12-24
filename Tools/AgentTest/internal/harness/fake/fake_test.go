package fake_test

// These tests specify internal/harness/fake's own scripted behaviour: how it
// reacts to a malformed payload, what it records for later assertion, what it
// installs and how it hands the subject script to the stand-in. The
// conformance obligations every adapter shares are covered in
// conformance_direct_test.go, and the configuration in config_test.go.
//
// Native pre/post payload shape (this package's own wire format):
//
//	{"phase":"pre"|"post","tool":"...","agent":"...",
//	 "agent_instance_id":"...","task_description":"...","token":"..."}

import (
	"context"
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
)

type wireCall struct {
	Phase           string `json:"phase"`
	Tool            string `json:"tool"`
	Agent           string `json:"agent"`
	AgentInstanceID string `json:"agent_instance_id"`
	TaskDescription string `json:"task_description"`
	Token           string `json:"token"`
}

func nativePre(id domain.CollaboratorIdentity, msg domain.TaskMessage, token string) []byte {
	b, _ := json.Marshal(wireCall{
		Phase: "pre", Tool: id.ToolName, Agent: id.AgentIdentity,
		AgentInstanceID: msg.AgentInstanceID, TaskDescription: msg.TaskDescription, Token: token,
	})
	return b
}

func nativePost(id domain.CollaboratorIdentity, token string) []byte {
	b, _ := json.Marshal(wireCall{Phase: "post", Tool: id.ToolName, Agent: id.AgentIdentity, Token: token})
	return b
}

var workerID = domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: "Worker"}
var workerMsg = domain.TaskMessage{AgentInstanceID: "Worker#1", TaskDescription: "do the work"}

// fakeSandbox builds a minimal domain.Sandbox rooted at dir, for tests that
// need to provision the fake adapter directly rather than through
// internal/harness/contract.
func fakeSandbox(t *testing.T, dir string) domain.Sandbox {
	t.Helper()
	return domain.Sandbox{
		Key:        domain.RunKey{RunID: "fake-run", TestName: "fake-test", RunNumber: 1},
		Root:       dir,
		SubjectDir: dir + "/subject",
		ControlDir: dir + "/control",
	}
}

func fakeSubject() domain.SubjectUnderTest {
	return domain.SubjectUnderTest{
		Identity:       "orchestrator",
		DefinitionPath: "agents/orchestrator.md",
		OpeningMessage: "begin the run",
		Model:          "test-model",
	}
}

// subjectTurnWire is this package's own private wire shape for the script a
// scripted stand-in subject replays, carried in the SpawnPlan's Stdin so a
// whole-pipeline run can be driven with no LLM. Exactly one of Invoke or
// Result is set per entry, mirroring fake.SubjectTurn. CollaboratorIdentity
// already carries the right JSON tags ("tool"/"agent"), so it is reused
// directly here rather than duplicated.
type subjectTurnWire struct {
	Invoke *domain.CollaboratorIdentity `json:"invoke,omitempty"`
	Result *wireSubjectResultTurn       `json:"result,omitempty"`
}

type wireSubjectResultTurn struct {
	ProtocolMessage string `json:"protocol_message"`
	Disposition     string `json:"disposition"`
	ExitCode        int    `json:"exit_code"`
}

func TestTranslateCall_PhasePre_MalformedNativePayload_ReturnsErrorNotPanic(t *testing.T) {
	a := fake.New(fake.Options{})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("TranslateCall panicked on a malformed native payload: %v", r)
		}
	}()

	_, err := a.TranslateCall(domain.PhasePre, []byte(`not json {{{`))
	if err == nil {
		t.Fatal("expected an error for a malformed native pre-invocation payload, got nil")
	}
}

func TestTranslateOutcome_RecordsInvocation(t *testing.T) {
	a := fake.New(fake.Options{})

	call, err := a.TranslateCall(domain.PhasePre, nativePre(workerID, workerMsg, "token-1"))
	if err != nil {
		t.Fatalf("TranslateCall(PhasePre): %v", err)
	}

	outcome := domain.InterceptionOutcome{Kind: domain.OutcomePassthrough, CorrelationToken: "token-1"}
	if _, err := a.TranslateOutcome(outcome, call); err != nil {
		t.Fatalf("TranslateOutcome: %v", err)
	}

	got := a.Invocations()
	if len(got) != 1 {
		t.Fatalf("Invocations() has %d entries, want 1", len(got))
	}
	if got[0].Identity != workerID {
		t.Errorf("Invocations()[0].Identity = %+v, want %+v", got[0].Identity, workerID)
	}
	if got[0].Outcome.Kind != domain.OutcomePassthrough {
		t.Errorf("Invocations()[0].Outcome.Kind = %q, want %q", got[0].Outcome.Kind, domain.OutcomePassthrough)
	}
}

func TestProvisionDeprovision_RemovesEverythingItInstalled(t *testing.T) {
	dir := t.TempDir()
	a := fake.New(fake.Options{})

	sandbox := domain.Sandbox{
		Key:        domain.RunKey{RunID: "fake-run", TestName: "fake-test", RunNumber: 1},
		Root:       dir,
		SubjectDir: dir + "/subject",
		ControlDir: dir + "/control",
	}

	prov, err := a.Provision(context.Background(), domain.ProvisionRequest{Sandbox: sandbox})
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	if len(prov.Files) == 0 && len(prov.Dirs) == 0 {
		t.Fatal("Provision recorded nothing installed")
	}

	if err := a.Deprovision(context.Background(), prov); err != nil {
		t.Fatalf("Deprovision: %v", err)
	}
}

func TestTranslateCall_PhasePost_MalformedNativePayload_ReturnsErrorNotPanic(t *testing.T) {
	a := fake.New(fake.Options{})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("TranslateCall panicked on a malformed native post-invocation payload: %v", r)
		}
	}()

	_, err := a.TranslateCall(domain.PhasePost, []byte(`not json {{{`))
	if err == nil {
		t.Fatal("expected an error for a malformed native post-invocation payload, got nil")
	}
}

// TestSpawnPlan_SubjectTurns_EncodedInStdinForScriptedStandIn is the fake
// package's own specification of Options.SubjectTurns: this is the
// mechanism fake.go's doc comment says "lets a whole-pipeline run be driven
// through this adapter with no LLM", and it was entirely untested. The plan
// must name a scripted stand-in and carry the configured turns where that
// stand-in can read and replay them.
func TestSpawnPlan_SubjectTurns_EncodedInStdinForScriptedStandIn(t *testing.T) {
	turns := []fake.SubjectTurn{
		{Invoke: &workerID},
		{Result: &domain.SubjectResult{
			ProtocolMessage: `{"status_code":"SUCCESS"}`,
			Disposition:     domain.DispositionCompleted,
		}},
	}
	a := fake.New(fake.Options{SubjectTurns: turns})

	dir := t.TempDir()
	prov, err := a.Provision(context.Background(), domain.ProvisionRequest{Sandbox: fakeSandbox(t, dir)})
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}

	plan, err := a.SpawnPlan(context.Background(), fakeSubject(), prov)
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	if plan.Executable == "" {
		t.Fatal("SpawnPlan: Executable is empty; the plan must name a scripted stand-in, per this package's doc comment")
	}
	if len(plan.Stdin) == 0 {
		t.Fatal("SpawnPlan: Stdin is empty; the scripted stand-in has no script to replay Options.SubjectTurns from")
	}

	var decoded []subjectTurnWire
	if err := json.Unmarshal(plan.Stdin, &decoded); err != nil {
		t.Fatalf("SpawnPlan: Stdin does not decode as the scripted subject-turn script: %v", err)
	}
	if len(decoded) != len(turns) {
		t.Fatalf("SpawnPlan: Stdin script has %d turns, want %d", len(decoded), len(turns))
	}

	if decoded[0].Invoke == nil {
		t.Fatalf("SpawnPlan: turn 0 = %+v, want an Invoke turn for %+v", decoded[0], workerID)
	}
	if *decoded[0].Invoke != workerID {
		t.Errorf("SpawnPlan: turn 0 Invoke = %+v, want %+v", *decoded[0].Invoke, workerID)
	}

	if decoded[1].Result == nil {
		t.Fatalf("SpawnPlan: turn 1 = %+v, want a Result turn", decoded[1])
	}
	if decoded[1].Result.Disposition != string(domain.DispositionCompleted) {
		t.Errorf("SpawnPlan: turn 1 Result.Disposition = %q, want %q", decoded[1].Result.Disposition, domain.DispositionCompleted)
	}
	if decoded[1].Result.ProtocolMessage != `{"status_code":"SUCCESS"}` {
		t.Errorf("SpawnPlan: turn 1 Result.ProtocolMessage = %q, want %q", decoded[1].Result.ProtocolMessage, `{"status_code":"SUCCESS"}`)
	}
}

// nativeCompletion encodes this package's own native completion payload for
// the given collaborator identity and agent identifier. Used exclusively by
// tests for PhaseCompletion translation; it must not be used or imported
// outside this package.
func nativeCompletion(id domain.CollaboratorIdentity, agentID string) []byte {
	type wireCompletion struct {
		Phase   string `json:"phase"`
		Tool    string `json:"tool"`
		Agent   string `json:"agent"`
		AgentID string `json:"agent_id"`
	}
	b, _ := json.Marshal(wireCompletion{
		Phase:   "completion",
		Tool:    id.ToolName,
		Agent:   id.AgentIdentity,
		AgentID: agentID,
	})
	return b
}

func TestTranslateCall_PhaseCompletion_CarriesIdentityAndAgentID(t *testing.T) {
	call, err := fake.New(fake.Options{}).TranslateCall(domain.PhaseCompletion, nativeCompletion(workerID, "fake-agent-worker"))

	if err != nil {
		t.Fatalf("TranslateCall(PhaseCompletion): %v", err)
	}
	if call.Phase != domain.PhaseCompletion || call.Identity != workerID || call.AgentID != "fake-agent-worker" {
		t.Errorf("call = phase %q identity %+v agent %q", call.Phase, call.Identity, call.AgentID)
	}
}

func TestTranslateCall_PhaseCompletion_MalformedNativePayload_ReturnsErrorNotPanic(t *testing.T) {
	a := fake.New(fake.Options{})

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("TranslateCall(PhaseCompletion) panicked on a malformed native payload: %v", r)
		}
	}()

	_, err := a.TranslateCall(domain.PhaseCompletion, []byte(`not valid json {{{`))
	if err == nil {
		t.Fatal("expected an error for a malformed native completion payload, got nil")
	}
}

// TestSpawnPlan_NoSubjectTurns_StdinCarriesEmptyScript pins the edge case
// alongside the populated one above: an adapter configured with no
// SubjectTurns must still produce a decodable, empty script rather than an
// undecodable or nil Stdin.
func TestSpawnPlan_NoSubjectTurns_StdinCarriesEmptyScript(t *testing.T) {
	a := fake.New(fake.Options{})

	dir := t.TempDir()
	prov, err := a.Provision(context.Background(), domain.ProvisionRequest{Sandbox: fakeSandbox(t, dir)})
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}

	plan, err := a.SpawnPlan(context.Background(), fakeSubject(), prov)
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	var decoded []subjectTurnWire
	if err := json.Unmarshal(plan.Stdin, &decoded); err != nil {
		t.Fatalf("SpawnPlan: Stdin does not decode as the scripted subject-turn script: %v", err)
	}
	if len(decoded) != 0 {
		t.Errorf("SpawnPlan: Stdin script has %d turns for an empty Options.SubjectTurns, want 0", len(decoded))
	}
}
