package claudecode_test

// What the generated mod does with a subagent's model requests: it answers them
// with exactly the released reply, waits by repeated short calls, links every
// reply through identifiers, and never lets the real model answer.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/harness/claudecode"
)

// awkwardModReply holds the characters a careless encoding changes.
const awkwardModReply = "{ \"status_code\" : \"SUCCESS\",\n\t\"note\": \"<a&b> \u017elu\u0165 \U0001F600 \\\"q\\\"\" }\n"

// testVocabulary matches words that would tell the subject it is exercised.
var testVocabulary = regexp.MustCompile(`(?i)stub|mock|agent[-_ ]?test|fake|fixture|\btest(s|ing)?\b`)

func requireAnswer(t *testing.T, out modOutcome, name, want string) {
	t.Helper()
	turn, ok := out.Turns[name]
	if !ok || !turn.Done {
		t.Fatalf("turn %s did not finish: %+v", name, turn)
	}
	if turn.ModelCalled {
		t.Errorf("turn %s: the real model was called", name)
	}
	if turn.Text != want {
		t.Errorf("turn %s: streamed text = %q, want %q", name, turn.Text, want)
	}
	if turn.Answer != want {
		t.Errorf("turn %s: answer = %q, want %q", name, turn.Answer, want)
	}
	assertNoHarnessFault(t, out.ControlDir)
}

func harnessFaultFiles(t *testing.T, controlDir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(controlDir, "harness-faults", "*"))
	if err != nil {
		t.Fatalf("listing fault files: %v", err)
	}
	return files
}

// assertNoHarnessFault asserts that a delivery left no fault file, which would
// turn the run into an infrastructure failure.
func assertNoHarnessFault(t *testing.T, controlDir string) {
	t.Helper()
	if files := harnessFaultFiles(t, controlDir); len(files) != 0 {
		t.Errorf("harness fault files = %v, want none", files)
	}
}

func waitHoldOf(t *testing.T, c modCall) time.Duration {
	t.Helper()
	for i, a := range c.Args {
		if a == "--wait-hold" && i+1 < len(c.Args) {
			d, err := time.ParseDuration(c.Args[i+1])
			if err != nil {
				t.Fatalf("--wait-hold %q: %v", c.Args[i+1], err)
			}
			return d
		}
	}
	t.Fatalf("call has no --wait-hold: %v", c.Args)
	return 0
}

func TestMod_AnswersTheSubagentWithExactlyTheReply(t *testing.T) {
	steps := append(dispatchSteps("toolu_A", "agent-a", "Worker"), modStep{Kind: "await", Name: "toolu_A"})

	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Reply: awkwardModReply}},
		Scenario: modScenario{Steps: steps},
	})

	requireAnswer(t, out, "toolu_A", awkwardModReply)
}

func TestMod_ReleaseCallCarriesTheIdentifiersAndTheRoute(t *testing.T) {
	steps := append(dispatchSteps("toolu_A", "agent-a", "Worker"), modStep{Kind: "await", Name: "toolu_A"})

	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Reply: "done"}},
		Scenario: modScenario{Steps: steps},
	})

	if len(out.Calls) == 0 {
		t.Fatal("the mod never called the interceptor")
	}
	c := out.Calls[0]
	var stdin map[string]any
	if err := json.Unmarshal([]byte(c.Stdin), &stdin); err != nil {
		t.Fatalf("stdin %q is not JSON: %v", c.Stdin, err)
	}
	want := map[string]any{"tool_use_id": "toolu_A", "agent_id": "agent-a", "agent_type": "Worker"}
	for k, v := range want {
		if stdin[k] != v {
			t.Errorf("stdin[%q] = %v, want %v", k, stdin[k], v)
		}
	}
	joined := strings.Join(c.Args, " ")
	for _, part := range []string{"--harness " + claudecode.HarnessID, "--phase release", "--control-dir " + out.ControlDir} {
		if !strings.Contains(joined, part) {
			t.Errorf("args %q lack %q", joined, part)
		}
	}
	if hold := waitHoldOf(t, c); hold <= 0 || hold > 500*time.Millisecond {
		t.Errorf("--wait-hold = %s, want above 0 and at most 500ms", hold)
	}
}

func TestMod_FurtherRequestsOfTheSameSubagentNeverReachTheModel(t *testing.T) {
	steps := append(dispatchSteps("toolu_A", "agent-a", "Worker"),
		modStep{Kind: "await", Name: "toolu_A"},
		modStep{Kind: "turn", Name: "second", AgentID: "agent-a", Index: 1},
		modStep{Kind: "await", Name: "second"},
		modStep{Kind: "turn", Name: "third", AgentID: "agent-a", Index: 2},
		modStep{Kind: "await", Name: "third"},
	)

	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Reply: "done"}},
		Scenario: modScenario{Steps: steps},
	})

	requireAnswer(t, out, "toolu_A", "done")
	if len(out.ModelCalls) != 0 {
		t.Errorf("model calls = %v, want none", out.ModelCalls)
	}
}

func TestMod_OrchestratorRequestsAreUntouchedWhileAReplyIsHeld(t *testing.T) {
	steps := append(dispatchSteps("toolu_A", "agent-a", "Worker"),
		modStep{Kind: "waitCalls", ToolUseID: "toolu_A", Count: 1},
		modStep{Kind: "turn", Name: "orchestrator"},
		modStep{Kind: "await", Name: "orchestrator"},
		modStep{Kind: "open", ToolUseID: "toolu_A"},
		modStep{Kind: "await", Name: "toolu_A"},
	)

	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Gate: true, Reply: "done"}},
		Scenario: modScenario{Steps: steps},
	})

	orchestrator := out.Turns["orchestrator"]
	if !orchestrator.ModelCalled || orchestrator.Answer != "REAL-MODEL" {
		t.Errorf("orchestrator turn = %+v, want it answered by the model", orchestrator)
	}
	if orchestrator.Order > out.Turns["toolu_A"].Order {
		t.Error("the orchestrator waited for the held reply")
	}
	requireAnswer(t, out, "toolu_A", "done")
}

func TestMod_WaitsByRepeatedShortCallsBeyondTheHookTimeLimit(t *testing.T) {
	steps := append(dispatchSteps("toolu_A", "agent-a", "Worker"),
		modStep{Kind: "sleep", Ms: 2500},
		modStep{Kind: "open", ToolUseID: "toolu_A"},
		modStep{Kind: "await", Name: "toolu_A"},
	)

	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Gate: true, Reply: "late"}},
		Scenario: modScenario{BudgetMs: 1500, ProcessLimitMs: 5000, Steps: steps},
	})

	requireAnswer(t, out, "toolu_A", "late")
	if len(out.Calls) < 3 {
		t.Errorf("interceptor calls = %d, want several short ones", len(out.Calls))
	}
	for _, c := range out.Calls {
		if hold := waitHoldOf(t, c); hold <= 0 || hold > 500*time.Millisecond {
			t.Errorf("--wait-hold = %s, want above 0 and at most 500ms", hold)
		}
	}
}

type modDispatch struct{ token, agentID, agentType string }

// twoAgentsTwoCopies are two agents with two identical copies each.
var twoAgentsTwoCopies = []modDispatch{
	{"toolu_1", "agent-1", "Worker"},
	{"toolu_2", "agent-2", "Worker"},
	{"toolu_3", "agent-3", "Reviewer"},
	{"toolu_4", "agent-4", "Reviewer"},
}

// gatedScripts gives every dispatch its own held reply.
func gatedScripts(dispatches []modDispatch) map[string]dispatchScript {
	scripts := map[string]dispatchScript{}
	for _, d := range dispatches {
		scripts[d.token] = dispatchScript{Gate: true, Reply: "reply of " + d.token}
	}
	return scripts
}

// releaseInReverse opens and awaits the dispatches, last one first.
func releaseInReverse(dispatches []modDispatch) []modStep {
	var steps []modStep
	for i := len(dispatches) - 1; i >= 0; i-- {
		token := dispatches[i].token
		steps = append(steps,
			modStep{Kind: "open", ToolUseID: token},
			modStep{Kind: "await", Name: token})
	}
	return steps
}

func requireOwnRepliesInReverseOrder(t *testing.T, out modOutcome, dispatches []modDispatch) {
	t.Helper()
	for i, d := range dispatches {
		requireAnswer(t, out, d.token, "reply of "+d.token)
		if want := len(dispatches) - i; out.Turns[d.token].Order != want {
			t.Errorf("%s finished as number %d, want %d", d.token, out.Turns[d.token].Order, want)
		}
	}
}

func TestMod_TwoAgentsAndTwoCopiesReleasedInReverseOrderEachGetTheirOwnReply(t *testing.T) {
	var steps []modStep
	for _, d := range twoAgentsTwoCopies {
		steps = append(steps, dispatchSteps(d.token, d.agentID, d.agentType)...)
	}
	steps = append(steps, releaseInReverse(twoAgentsTwoCopies)...)

	out := runMod(t, modRun{Scripts: gatedScripts(twoAgentsTwoCopies), Scenario: modScenario{Steps: steps}})

	requireOwnRepliesInReverseOrder(t, out, twoAgentsTwoCopies)
}

func TestMod_FirstRequestsInAnotherOrderThanTheStartsAreStillLinked(t *testing.T) {
	var steps []modStep
	for _, d := range twoAgentsTwoCopies {
		steps = append(steps, modStep{Kind: "spawn", ToolUseID: d.token, AgentID: d.agentID, AgentType: d.agentType})
	}
	for i := len(twoAgentsTwoCopies) - 1; i >= 0; i-- {
		d := twoAgentsTwoCopies[i]
		steps = append(steps, modStep{Kind: "turn", Name: d.token, AgentID: d.agentID})
	}
	steps = append(steps, releaseInReverse(twoAgentsTwoCopies)...)

	out := runMod(t, modRun{Scripts: gatedScripts(twoAgentsTwoCopies), Scenario: modScenario{Steps: steps}})

	requireOwnRepliesInReverseOrder(t, out, twoAgentsTwoCopies)
}

func TestMod_StartsSettlingInAnotherOrderThanTheDispatchesAreStillLinked(t *testing.T) {
	steps := []modStep{
		{Kind: "spawn", ToolUseID: "toolu_A", AgentID: "agent-a", AgentType: "Worker", SettleAfterMs: 800},
		{Kind: "spawn", ToolUseID: "toolu_B", AgentID: "agent-b", AgentType: "Worker", SettleAfterMs: 200},
		{Kind: "turn", Name: "toolu_A", AgentID: "agent-a"},
		{Kind: "turn", Name: "toolu_B", AgentID: "agent-b"},
		{Kind: "await", Name: "toolu_A"},
		{Kind: "await", Name: "toolu_B"},
	}

	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Reply: "for A"}, "toolu_B": {Reply: "for B"}},
		Scenario: modScenario{Steps: steps},
	})

	requireAnswer(t, out, "toolu_A", "for A")
	requireAnswer(t, out, "toolu_B", "for B")
}

func TestMod_ModelRequestBeforeTheStartIsReportedIsStillLinked(t *testing.T) {
	steps := []modStep{
		{Kind: "spawn", ToolUseID: "toolu_A", AgentID: "agent-a", AgentType: "Worker", SettleAfterMs: 500},
		{Kind: "turn", Name: "toolu_A", AgentID: "agent-a"},
		{Kind: "await", Name: "toolu_A"},
	}

	out := runMod(t, modRun{
		Scripts:  map[string]dispatchScript{"toolu_A": {Reply: "linked"}},
		Scenario: modScenario{Steps: steps},
	})

	requireAnswer(t, out, "toolu_A", "linked")
}

func TestMod_TheDispatchToolItselfStaysGenuine(t *testing.T) {
	out := runMod(t, modRun{Scenario: modScenario{Steps: []modStep{
		{Kind: "tool", ToolUseID: "toolu_A"},
		{Kind: "spawn", ToolUseID: "toolu_A", AgentID: "agent-a", AgentType: "Worker"},
		// A start the host rejects reports no agent ID.
		{Kind: "spawn", ToolUseID: "toolu_B", AgentType: "no-such-agent"},
	}}})

	if len(out.ToolCalls) != 4 {
		t.Fatalf("observed calls = %+v, want tool.call, tool.run and two agent.spawn", out.ToolCalls)
	}
	for _, c := range out.ToolCalls {
		if !c.ForwardedUnchanged {
			t.Errorf("%s: the dispatch did not reach the host unchanged", c.Event)
		}
		if !c.ResultUnchanged {
			t.Errorf("%s: the host's result did not come back unchanged", c.Event)
		}
	}
	assertNoHarnessFault(t, out.ControlDir)
}

// requireRefusal asserts that the failed dispatch was answered by a neutral
// text without the model and left a harness fault file naming it.
func requireRefusal(t *testing.T, out modOutcome, token string) {
	t.Helper()
	requireNeutralAnswerWithoutModel(t, out, token)
	requireFaultFor(t, out.ControlDir, token)
}

// requireNeutralAnswerWithoutModel asserts that the dispatch was answered by a
// neutral text and that no request reached the real model.
func requireNeutralAnswerWithoutModel(t *testing.T, out modOutcome, token string) {
	t.Helper()
	turn := out.Turns[token]
	if !turn.Done {
		t.Fatalf("turn did not finish: %+v", turn)
	}
	if turn.ModelCalled || len(out.ModelCalls) != 0 {
		t.Errorf("the real model was called: %+v", out.ModelCalls)
	}
	if turn.Answer == "" || turn.Answer != turn.Text {
		t.Errorf("answer = %q, text = %q, want the same non-empty refusal", turn.Answer, turn.Text)
	}
	if testVocabulary.MatchString(turn.Answer) || strings.Contains(turn.Answer, "diagnostic-detail") {
		t.Errorf("refusal text is not neutral: %q", turn.Answer)
	}
}

func requireFaultFor(t *testing.T, controlDir, token string) {
	t.Helper()
	faults := harnessFaults(t, controlDir)
	for _, fault := range faults {
		if fault.Token == token && fault.Cause != "" {
			return
		}
	}
	t.Errorf("no harness fault file names %s with a cause; faults: %+v", token, faults)
}

type harnessFault struct {
	Token string `json:"token"`
	Cause string `json:"cause"`
}

func harnessFaults(t *testing.T, controlDir string) []harnessFault {
	t.Helper()
	var faults []harnessFault
	for _, f := range harnessFaultFiles(t, controlDir) {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("reading fault file: %v", err)
		}
		var fault harnessFault
		if err := json.Unmarshal(data, &fault); err != nil {
			t.Fatalf("fault file %s is not JSON: %v", f, err)
		}
		faults = append(faults, fault)
	}
	return faults
}

func TestMod_FailuresNeverLetTheModelAnswer(t *testing.T) {
	text := func(s string) *string { return &s }
	// A well-formed delivery beside a non-zero exit must not be used.
	ignoredDelivery := text(`{"decision":"deliver","reply":"diagnostic-detail"}`)
	cases := []struct {
		name    string
		script  dispatchScript
		missing bool
		reject  bool
		limit   int
		overrun int
	}{
		{name: "program exits 1", script: dispatchScript{Exit: 1, Stderr: "diagnostic-detail", Stdout: ignoredDelivery}},
		{name: "program exits 2", script: dispatchScript{Exit: 2, Stderr: "diagnostic-detail", Stdout: ignoredDelivery}},
		{name: "answer is not JSON", script: dispatchScript{Stdout: text("diagnostic-detail {")}},
		{name: "answer is empty", script: dispatchScript{Stdout: text("")}},
		{name: "decision is unknown", script: dispatchScript{Stdout: text(`{"decision":"maybe"}`)}},
		{name: "refusal", script: dispatchScript{Stdout: text(`{"decision":"refuse","reason":"This operation could not be completed."}`)}},
		{name: "program cannot start", missing: true},
		{name: "program cannot start and the call rejects", missing: true, reject: true},
		{name: "program exceeds its time limit", script: dispatchScript{SleepMs: 30000}, limit: 1500},
		{name: "the hook overruns", script: dispatchScript{Gate: true, Reply: "never"}, overrun: 1000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			steps := []modStep{
				{Kind: "spawn", ToolUseID: "toolu_A", AgentID: "agent-a", AgentType: "Worker"},
				{Kind: "turn", Name: "toolu_A", AgentID: "agent-a", OverrunAfter: c.overrun},
				{Kind: "await", Name: "toolu_A"},
				{Kind: "turn", Name: "again", AgentID: "agent-a", Index: 1},
				{Kind: "await", Name: "again"},
			}

			out := runMod(t, modRun{
				Scripts:        map[string]dispatchScript{"toolu_A": c.script},
				MissingProgram: c.missing,
				Scenario: modScenario{
					ProcessLimitMs: c.limit, RejectUnstartable: c.reject, Steps: steps,
				},
			})

			requireRefusal(t, out, "toolu_A")
		})
	}
}

// When the fault file cannot be written the failure cannot be recorded, but the
// model must still not answer, even if reporting that fails too.
func TestMod_UnwritableFaultFileNeverLetsTheModelAnswer(t *testing.T) {
	cases := []struct {
		name    string
		script  dispatchScript
		overrun int
		failLog bool
	}{
		{name: "program fails", script: dispatchScript{Exit: 1, Stderr: "diagnostic-detail"}},
		{name: "the hook overruns", script: dispatchScript{Gate: true, Reply: "never"}, overrun: 1000},
		{name: "logging fails too", script: dispatchScript{Exit: 1, Stderr: "diagnostic-detail"}, failLog: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			steps := []modStep{
				{Kind: "spawn", ToolUseID: "toolu_A", AgentID: "agent-a", AgentType: "Worker"},
				{Kind: "turn", Name: "toolu_A", AgentID: "agent-a", OverrunAfter: c.overrun},
				{Kind: "await", Name: "toolu_A"},
				{Kind: "turn", Name: "again", AgentID: "agent-a", Index: 1},
				{Kind: "await", Name: "again"},
			}

			out := runMod(t, modRun{
				Scripts:  map[string]dispatchScript{"toolu_A": c.script},
				Scenario: modScenario{FailFaultWrites: true, FailLog: c.failLog, Steps: steps},
			})

			requireNeutralAnswerWithoutModel(t, out, "toolu_A")
		})
	}
}

// A request of a subagent whose start was never reported cannot be linked; the
// host's time limit ends the wait and the model must still not answer.
func TestMod_UnlinkableSubagentRequestNeverReachesTheModel(t *testing.T) {
	steps := []modStep{
		{Kind: "turn", Name: "orphan", AgentID: "agent-orphan", OverrunAfter: 1000},
		{Kind: "await", Name: "orphan"},
	}

	out := runMod(t, modRun{Scenario: modScenario{Steps: steps}})

	if turn := out.Turns["orphan"]; turn.ModelCalled || turn.Answer == "" {
		t.Errorf("turn = %+v, want a refusal without the model", turn)
	}
	faults := harnessFaults(t, out.ControlDir)
	if len(faults) == 0 || faults[0].Cause == "" {
		t.Errorf("faults = %+v, want one with a cause", faults)
	}
}
