package claudecode_test

// Helpers that run the generated mod under node. The sandbox is provisioned for
// real, the installed mod is copied next to the driver's scenario, and the
// interceptor executable the mod calls is a fake script run by node that
// records its arguments and stdin and answers from a per-dispatch script. Every
// assertion is therefore about what the mod actually does.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

type modStep struct {
	Kind          string `json:"kind"`
	Name          string `json:"name,omitempty"`
	ToolUseID     string `json:"toolUseID,omitempty"`
	AgentID       string `json:"agentId,omitempty"`
	AgentType     string `json:"agentType,omitempty"`
	Index         int    `json:"index,omitempty"`
	Count         int    `json:"count,omitempty"`
	Ms            int    `json:"ms,omitempty"`
	SettleAfterMs int    `json:"settleAfterMs,omitempty"`
	OverrunAfter  int    `json:"overrunAfterMs,omitempty"`
}

type modScenario struct {
	LogPath           string      `json:"logPath"`
	BudgetMs          int         `json:"budgetMs,omitempty"`
	ProcessLimitMs    int         `json:"processLimitMs,omitempty"`
	RejectUnstartable bool        `json:"rejectUnstartable,omitempty"`
	FailFaultWrites   bool        `json:"failFaultWrites,omitempty"`
	FailLog           bool        `json:"failLog,omitempty"`
	AbortCalls        []abortCall `json:"abortCalls,omitempty"`
	Steps             []modStep   `json:"steps"`
	// MarkerFailMs makes writing the marker fail for this long after the first
	// attempt, -1 for ever.
	MarkerFailMs int `json:"markerFailMs,omitempty"`
}

// abortCall makes the host reject one release call of a dispatch, counted from
// 1, as when the harness ends the waiting subagent.
type abortCall struct {
	ToolUseID string `json:"toolUseID"`
	OnCall    int    `json:"onCall"`
	Name      string `json:"name,omitempty"`
	Message   string `json:"message,omitempty"`
}

// dispatchScript is how the fake interceptor answers one dispatch.
type dispatchScript struct {
	Reply   string  `json:"reply,omitempty"`
	Gate    bool    `json:"gate,omitempty"`
	Stdout  *string `json:"stdout,omitempty"`
	Exit    int     `json:"exit,omitempty"`
	Stderr  string  `json:"stderr,omitempty"`
	SleepMs int     `json:"sleepMs,omitempty"`
	// Waits answers this many calls with "wait" before the rest applies.
	Waits int `json:"waits,omitempty"`
}

type modRun struct {
	Scripts  map[string]dispatchScript // by tool_use_id
	Scenario modScenario
	// MissingProgram makes the interceptor path name a file that does not exist.
	MissingProgram bool
	// CallLimitMs replaces the mod's own time limit of one release call.
	CallLimitMs int
	// BeforeStart is called with the marker's path before the mod runs.
	BeforeStart func(markerPath string)
}

// setCallLimit rewrites the release call limit defined in the copied mod.
func setCallLimit(t *testing.T, modDir string, limitMs int) {
	t.Helper()
	definition := regexp.MustCompile(`const CALL_LIMIT_MS = \d+`)
	files, err := filepath.Glob(filepath.Join(modDir, "hooks", "*"))
	if err != nil {
		t.Fatalf("listing the mod: %v", err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("reading %s: %v", f, err)
		}
		if definition.Match(data) {
			writeModFile(t, f, definition.ReplaceAllString(string(data),
				fmt.Sprintf("const CALL_LIMIT_MS = %d", limitMs)))
			return
		}
	}
	t.Fatalf("the mod defines no CALL_LIMIT_MS: %v", files)
}

type turnResult struct {
	Text        string `json:"text"`
	Answer      string `json:"answer"`
	ModelCalled bool   `json:"modelCalled"`
	Order       int    `json:"order"`
	Done        bool   `json:"done"`
	Error       string `json:"error"`
	StopReason  string `json:"stopReason"`
}

type modDriverResult struct {
	Events     []string              `json:"events"`
	Turns      map[string]turnResult `json:"turns"`
	ModelCalls []struct {
		AgentID string `json:"agentId"`
	} `json:"modelCalls"`
	ToolCalls []struct {
		Event              string `json:"event"`
		ForwardedUnchanged bool   `json:"forwardedUnchanged"`
		ResultUnchanged    bool   `json:"resultUnchanged"`
	} `json:"toolCalls"`
	// MarkerAttempts holds the time in ms of each write of the marker while
	// MarkerFailMs was set.
	MarkerAttempts []int64 `json:"markerAttempts"`
	// MarkerWrites and MarkerWriteFailures count the writes of the marker that
	// succeeded and that were rejected.
	MarkerWrites        int `json:"markerWrites"`
	MarkerWriteFailures int `json:"markerWriteFailures"`
	// RejectedFaultWrites holds the file name of each harness fault whose write
	// was rejected because of FailFaultWrites.
	RejectedFaultWrites []string `json:"rejectedFaultWrites"`

	LoadError string `json:"loadError"`
	StepError string `json:"stepError"`
}

type modOutcome struct {
	modDriverResult
	Calls      []modCall
	ControlDir string
}

type modCall struct {
	Args  []string `json:"args"`
	Phase string   `json:"phase"`
	Stdin string   `json:"stdin"`
}

func modDriverPath(t *testing.T, name string) string {
	t.Helper()
	return fixtureBundleDir(t, filepath.Join("mod_driver", name))
}

func requireNodeForMod(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed; the generated mod cannot be executed")
	}
	return node
}

// modRootOf returns the plugin directory Provision recorded: the parent of its
// .claude-plugin directory.
func modRootOf(t *testing.T, prov domain.Provisioning) string {
	t.Helper()
	for _, f := range prov.Files {
		if filepath.Base(f) == "plugin.json" && filepath.Base(filepath.Dir(f)) == ".claude-plugin" {
			return filepath.Dir(filepath.Dir(f))
		}
	}
	t.Fatalf("Provision recorded no mod (.claude-plugin/plugin.json) in %v", prov.Files)
	return ""
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(from, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	})
	if err != nil {
		t.Fatalf("copying the mod: %v", err)
	}
}

// runMod provisions a sandbox, replays the scenario against its mod and returns
// what the driver observed plus every call the fake interceptor received.
func runMod(t *testing.T, run modRun) modOutcome {
	t.Helper()
	node := requireNodeForMod(t)
	scriptDir := t.TempDir()
	sb := newSandbox(t, t.TempDir())
	writeDefaultDefinition(t, sb)
	if run.BeforeStart != nil {
		run.BeforeStart(filepath.Join(sb.ControlDir, pluginMarkerFile))
	}

	interceptor := node
	if run.MissingProgram {
		interceptor = filepath.Join(scriptDir, "no-such-program")
	}
	adapter := claudecode.New(claudecode.Options{})
	prov, err := adapter.Provision(testContext(), domain.ProvisionRequest{
		Sandbox:         sb,
		Subject:         spawnTestSubject(),
		InterceptorPath: interceptor,
		InterceptorArgs: []string{modDriverPath(t, "fake_interceptor.mjs"), scriptDir},
	})
	if err != nil {
		t.Fatalf("Provision: %v", err)
	}
	plan, err := adapter.SpawnPlan(testContext(), spawnTestSubject(), prov)
	if err != nil {
		t.Fatalf("SpawnPlan: %v", err)
	}

	modDir := filepath.Join(scriptDir, "mod")
	copyTree(t, modRootOf(t, prov), modDir)
	writeModFile(t, filepath.Join(modDir, "package.json"), `{"type":"module"}`)
	if run.CallLimitMs > 0 {
		setCallLimit(t, modDir, run.CallLimitMs)
	}

	for token, script := range run.Scripts {
		data, err := json.Marshal(script)
		if err != nil {
			t.Fatalf("marshal script: %v", err)
		}
		writeModFile(t, filepath.Join(scriptDir, "script-"+token+".json"), string(data))
	}
	run.Scenario.LogPath = filepath.Join(scriptDir, "log.jsonl")
	scenario, err := json.Marshal(run.Scenario)
	if err != nil {
		t.Fatalf("marshal scenario: %v", err)
	}
	scenarioPath := filepath.Join(scriptDir, "scenario.json")
	writeModFile(t, scenarioPath, string(scenario))
	resultPath := filepath.Join(scriptDir, "result.json")

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, modDriverPath(t, "drive.mjs"), modDir, scenarioPath, resultPath)
	cmd.Env = append(append(os.Environ(), plan.Env...), "NODE_NO_WARNINGS=1")
	if out, runErr := cmd.CombinedOutput(); runErr != nil {
		t.Fatalf("driver failed: %v\n%s", runErr, out)
	}
	return readModOutcome(t, resultPath, run.Scenario.LogPath, sb.ControlDir)
}

func readModOutcome(t *testing.T, resultPath, logPath, controlDir string) modOutcome {
	t.Helper()
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("driver wrote no result: %v", err)
	}
	out := modOutcome{ControlDir: controlDir}
	if err := json.Unmarshal(data, &out.modDriverResult); err != nil {
		t.Fatalf("parsing driver result: %v\n%s", err, data)
	}
	if strings.Contains(out.LoadError, "ERR_UNKNOWN_FILE_EXTENSION") {
		t.Skipf("this node cannot import TypeScript directly: %s", out.LoadError)
	}
	if out.LoadError != "" {
		t.Fatalf("generated mod does not load: %s", out.LoadError)
	}
	if out.StepError != "" {
		t.Fatalf("scenario failed: %s", out.StepError)
	}
	for name, turn := range out.Turns {
		if turn.Error != "" {
			t.Fatalf("turn %s failed: %s", name, turn.Error)
		}
	}
	logData, err := os.ReadFile(logPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("reading the call log: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(logData)), "\n") {
		if line == "" {
			continue
		}
		var c modCall
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatalf("bad call log line %q: %v", line, err)
		}
		out.Calls = append(out.Calls, c)
	}
	return out
}

func writeModFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// dispatchSteps starts the subagent of one dispatch and its first model request.
func dispatchSteps(token, agentID, agentType string) []modStep {
	return []modStep{
		{Kind: "spawn", ToolUseID: token, AgentID: agentID, AgentType: agentType},
		{Kind: "turn", Name: token, AgentID: agentID},
	}
}
