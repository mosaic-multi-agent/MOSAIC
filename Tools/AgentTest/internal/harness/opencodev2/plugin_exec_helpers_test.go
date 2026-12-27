package opencodev2_test

// Helpers that run the generated interceptor plugin under node. The plugin is
// provisioned for real, copied next to a driver script, and set up with a fake
// host. The interceptor executable in its bridges is a fake script run by node
// that records what it receives and prints a scripted reply, so every assertion
// is about what the plugin actually does.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

type obj = map[string]any

type pluginStep struct {
	Kind       string `json:"kind"`
	Label      string `json:"label,omitempty"`
	Input      obj    `json:"input,omitempty"`
	SessionID  string `json:"sessionID,omitempty"`
	ID         string `json:"id,omitempty"`
	Answer     string `json:"answer,omitempty"`
	Deliveries int    `json:"deliveries,omitempty"`
	MS         int    `json:"ms,omitempty"`
}

type pluginScenario struct {
	LogPath          string   `json:"logPath"`
	Agents           []obj    `json:"agents"`
	Denied           []string `json:"denied,omitempty"`
	WrappedAgentList bool     `json:"wrappedAgentList,omitempty"`
	NoToolHost       bool     `json:"noToolHost,omitempty"`
	// NoSubagentTool is a host without a tool named subagent.
	NoSubagentTool bool `json:"noSubagentTool,omitempty"`
	// TransformNeverRuns is a host that never calls the editor callback.
	TransformNeverRuns bool         `json:"transformNeverRuns,omitempty"`
	MarkerPath         string       `json:"markerPath"`
	ClampMS            int          `json:"clampMs,omitempty"`
	Steps              []pluginStep `json:"steps"`
	// RepeatSetups sets the plugin up this many more times, each writing the
	// marker again. TransformDelayMS replaces the host's delay of each.
	RepeatSetups     int `json:"repeatSetups,omitempty"`
	TransformDelayMS int `json:"transformDelayMs,omitempty"`
}

type stepResult struct {
	Kind       string `json:"kind"`
	Resolved   bool   `json:"resolved"`
	Calls      int    `json:"calls"`
	Deliveries int    `json:"deliveries"`
}

type executionResult struct {
	Threw  *string `json:"threw"`
	Result obj     `json:"result"`
}

type driverResult struct {
	ID               string                     `json:"id"`
	SetupError       string                     `json:"setupError"`
	ImportError      string                     `json:"importError"`
	Replaced         bool                       `json:"replaced"`
	LogAfterSetup    int                        `json:"logAfterSetup"`
	Steps            []stepResult               `json:"steps"`
	Executions       map[string]executionResult `json:"executions"`
	Deliveries       []obj                      `json:"deliveries"`
	Permissions      []obj                      `json:"permissions"`
	NativeCalls      int                        `json:"nativeCalls"`
	DefinitionBefore obj                        `json:"definitionBefore"`
	DefinitionAfter  obj                        `json:"definitionAfter"`
	Writes           []string                   `json:"writes"`
	Edits            int                        `json:"edits"`

	ExecuteToolRuns     []obj  `json:"executeToolRuns"`
	MarkerBeforeReplace bool   `json:"markerBeforeReplace"`
	MarkerAtReplace     string `json:"markerAtReplace"`

	ExecuteDefinitionBefore obj `json:"executeDefinitionBefore"`
	ExecuteDefinitionAfter  obj `json:"executeDefinitionAfter"`
}

type forwardedCall struct {
	Args    []string       `json:"args"`
	Phase   string         `json:"phase"`
	Stdin   string         `json:"stdin"`
	Payload map[string]any `json:"-"`
}

// pluginRun configures one execution. Files are placed in the fake
// interceptor's scenario directory; a non-empty Program replaces the
// interceptor executable.
type pluginRun struct {
	Files    map[string]string
	Program  string
	Scenario pluginScenario
	// MarkerFailMS makes writing the marker fail for this long after the first
	// attempt, -1 for ever; 0 leaves the file system alone.
	MarkerFailMS int
	// BeforeStart is called with the marker's path before the plugin runs.
	BeforeStart func(markerPath string)
}

type pluginOutcome struct {
	// MarkerAttempts holds the time in ms of each attempt to write the marker
	// while MarkerFailMS was set.
	MarkerAttempts []int64

	driverResult
	Calls      []forwardedCall
	ControlDir string
	Sandbox    domain.Sandbox
}

const acceptReply = `{"decision":"accept"}`

func requireNode(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed; the generated plugin cannot be executed")
	}
	return node
}

// accepting is a run whose pre calls are all accepted.
func accepting(steps ...pluginStep) pluginRun {
	return pluginRun{
		Files:    map[string]string{"reply-pre": acceptReply, "reply-dispatch_failed": `{}`},
		Scenario: pluginScenario{Steps: steps},
	}
}

func defaultAgents() []obj {
	return []obj{
		{"id": "worker", "mode": "subagent"},
		{"id": "checker", "mode": "all"},
		{"id": "boss", "mode": "primary"},
		{"id": "secret", "mode": "subagent"},
	}
}

// runPlugin executes the run against the generated plugin and returns what the
// driver observed plus every call the fake interceptor received.
func runPlugin(t *testing.T, run pluginRun) pluginOutcome {
	t.Helper()
	node := requireNode(t)
	scriptDir := t.TempDir()
	sb := newSandbox(t, t.TempDir())
	req := minimalProvisionRequest(sb)
	req.InterceptorPath = node
	if run.Program != "" {
		req.InterceptorPath = run.Program
	}
	req.InterceptorArgs = []string{testdataPath(t, "plugin_driver", "fake_interceptor.mjs"), scriptDir}

	pluginPath := filepath.Join(scriptDir, "plugin.mts")
	writeTestFile(t, pluginPath, provisionInterceptor(t, sb, req))
	for name, content := range run.Files {
		writeTestFile(t, filepath.Join(scriptDir, name), content)
	}
	run.Scenario.LogPath = filepath.Join(scriptDir, "log.jsonl")
	run.Scenario.MarkerPath = filepath.Join(sb.ControlDir, pluginMarkerFile)
	if run.Scenario.Agents == nil {
		run.Scenario.Agents = defaultAgents()
	}
	if run.Scenario.Steps == nil {
		run.Scenario.Steps = []pluginStep{} // marshal as [] so the driver can iterate
	}
	scenarioJSON, err := json.Marshal(run.Scenario)
	if err != nil {
		t.Fatalf("marshal scenario: %v", err)
	}
	scenarioPath := filepath.Join(scriptDir, "scenario.json")
	writeTestFile(t, scenarioPath, string(scenarioJSON))
	resultPath := filepath.Join(scriptDir, "result.json")

	attemptLog := filepath.Join(scriptDir, "marker-attempts")
	nodeArgs, env := markerConflict(t, run.MarkerFailMS, run.Scenario.MarkerPath, attemptLog)
	nodeArgs = append(nodeArgs, testdataPath(t, "plugin_driver", "drive.mjs"), pluginPath, scenarioPath, resultPath)
	if run.BeforeStart != nil {
		run.BeforeStart(run.Scenario.MarkerPath)
	}

	cmd := exec.Command(node, nodeArgs...)
	cmd.Env = append(append(os.Environ(), "NODE_NO_WARNINGS=1"), env...)
	timer := time.AfterFunc(2*time.Minute, func() { _ = cmd.Process.Kill() })
	out, runErr := cmd.CombinedOutput()
	timer.Stop()
	if runErr != nil {
		t.Fatalf("driver failed: %v\n%s", runErr, out)
	}
	outcome := readOutcome(t, resultPath, scriptDir, sb.ControlDir)
	outcome.Sandbox = sb
	outcome.MarkerAttempts = readAttempts(t, attemptLog)
	return outcome
}

func readOutcome(t *testing.T, resultPath, scriptDir, controlDir string) pluginOutcome {
	t.Helper()
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("driver wrote no result: %v", err)
	}
	var res driverResult
	if err := json.Unmarshal(data, &res); err != nil {
		t.Fatalf("parsing driver result: %v\n%s", err, data)
	}
	if strings.Contains(res.ImportError, "ERR_UNKNOWN_FILE_EXTENSION") {
		t.Skipf("this node cannot import TypeScript directly: %s", res.ImportError)
	}
	if res.ImportError != "" {
		t.Fatalf("generated plugin does not load under node: %s", res.ImportError)
	}
	out := pluginOutcome{driverResult: res, ControlDir: controlDir}
	out.Calls = readCalls(t, filepath.Join(scriptDir, "log.jsonl"))
	if len(res.Writes) != 0 {
		t.Errorf("plugin wrote to stdout/stderr: %q", res.Writes)
	}
	if res.NativeCalls != 0 {
		t.Errorf("the native subagent tool ran %d times, want never", res.NativeCalls)
	}
	return out
}

func readCalls(t *testing.T, logPath string) []forwardedCall {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		return nil
	}
	var calls []forwardedCall
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var c forwardedCall
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatalf("bad interceptor log line %q: %v", line, err)
		}
		if err := json.Unmarshal([]byte(c.Stdin), &c.Payload); err != nil {
			t.Fatalf("interceptor stdin is not a JSON object: %q: %v", c.Stdin, err)
		}
		calls = append(calls, c)
	}
	return calls
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// callsForPhase returns the forwarded calls for one phase, in order.
func (o pluginOutcome) callsForPhase(phase string) []forwardedCall {
	var out []forwardedCall
	for _, c := range o.Calls {
		if c.Phase == phase {
			out = append(out, c)
		}
	}
	return out
}

// ---- steps ----

func taskInput(agent, description string) obj {
	return obj{"agent": agent, "description": description, "prompt": "the prompt"}
}

// dispatch runs the tool once from the parent session ses_p.
func dispatch(label, id string, input obj) pluginStep {
	return pluginStep{Kind: "execute", Label: label, ID: id, SessionID: "ses_p", Input: input}
}

func deliverAnswer(reply string) string {
	b, _ := json.Marshal(map[string]string{"decision": "deliver", "reply": reply})
	return string(b)
}

// release lets the dispatch id go with reply and waits until the session has
// received deliveries messages.
func release(id, reply string, deliveries int) pluginStep {
	return pluginStep{Kind: "release", ID: id, Answer: deliverAnswer(reply), Deliveries: deliveries}
}

func awaitDeliveries(n int) pluginStep { return pluginStep{Kind: "awaitDeliveries", Deliveries: n} }
func idle(label, session string) pluginStep {
	return pluginStep{Kind: "idle", Label: label, SessionID: session}
}
func waitIdle(label string, ms int) pluginStep {
	return pluginStep{Kind: "waitIdle", Label: label, MS: ms}
}
func pause(ms int) pluginStep { return pluginStep{Kind: "sleep", MS: ms} }

// ---- assertions ----

// startedSession requires the dispatch to have returned normally and gives the
// session ID it reported.
func startedSession(t *testing.T, out pluginOutcome, label string) string {
	t.Helper()
	ex, ok := out.Executions[label]
	if !ok {
		t.Fatalf("dispatch %q did not run", label)
	}
	if ex.Threw != nil {
		t.Fatalf("dispatch %q failed: %q", label, *ex.Threw)
	}
	meta, _ := ex.Result["metadata"].(obj)
	session, _ := meta["sessionID"].(string)
	if session == "" {
		t.Fatalf("dispatch %q returned no session ID: %v", label, ex.Result)
	}
	return session
}

func assertFailed(t *testing.T, out pluginOutcome, label, want string) {
	t.Helper()
	ex := out.Executions[label]
	if ex.Threw == nil || *ex.Threw != want {
		got := "<no error>"
		if ex.Threw != nil {
			got = *ex.Threw
		}
		t.Errorf("dispatch %q failed with %q, want %q", label, got, want)
	}
}

func backgroundResult(session, description, reply string) string {
	return `<background-result kind="subagent" sessionID="` + session + `" state="completed" description="` +
		description + `">` + "\n" + reply + "\n</background-result>"
}

// assertDelivery requires d to be the genuine reply message of one dispatch.
func assertDelivery(t *testing.T, d obj, session, agent, description, reply string) {
	t.Helper()
	want := obj{
		"sessionID":   "ses_p",
		"description": description,
		"text":        backgroundResult(session, description, reply),
		"metadata":    obj{"source": "subagent", "childID": session, "agent": agent, "state": "completed"},
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("delivery = %#v\nwant %#v", d, want)
	}
}

func assertSubset(t *testing.T, want, got obj) {
	t.Helper()
	for k, w := range want {
		if g, ok := got[k]; !ok || !reflect.DeepEqual(w, g) {
			t.Errorf("payload[%q] = %v, want %v (payload %v)", k, g, w, got)
		}
	}
}
