package external_test

// A scripted fake module for failure and lifecycle tests. The test binary acts as the
// module when faultDirEnv is set: it reads its script from spec.json in that directory and
// records its starts, heartbeats and clean exit there.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

const (
	faultDirEnv = "MOSAIC_TEST_FAULT_DIR"

	// Trigger points that are not protocol methods.
	onStartup        = "startup"         // before any request is read
	onAfterHandshake = "after-handshake" // once the handshake is answered, without reading on

	stderrMarker = "fault-module-stderr-marker"
	faultExit    = 37

	// callTimeout is the request deadline where the module is expected to answer or die.
	callTimeout = 20 * time.Second
	// hangTimeout is the request deadline where the module never answers.
	hangTimeout = 3 * time.Second
)

// faultSpec scripts one fake module. The fault happens when request On arrives.
type faultSpec struct {
	On          string `json:"on"`
	Fault       string `json:"fault"` // crash, hang, text, array, wrong-id, no-id, protocol, error, bad-result
	Code        string `json:"code"`
	Message     string `json:"message"`
	ExitCode    int    `json:"exit_code"`
	StderrBytes int    `json:"stderr_bytes"` // filler written ahead of the stderr marker
	NoStderr    bool   `json:"no_stderr"`    // crash without writing anything to stderr
	FromStart   int    `json:"from_start"`   // fault only in the Nth and later processes
	ToStart     int    `json:"to_start"`     // last process that faults or answers LaterID; 0 = no limit
	OnlyFirst   bool   `json:"only_first"`   // fault only in the first process
	LaterID     string `json:"later_id"`     // harness id answered by the second and later processes
	OnEOF       string `json:"on_eof"`       // "" exits, "slow-exit" exits after a pause, "ignore" stays
}

// pastLimit reports whether the process numbered start is beyond the scripted processes.
func (s faultSpec) pastLimit(start int) bool { return s.ToStart > 0 && start > s.ToStart }

// init turns the test binary into the fake module before TestMain runs.
func init() {
	if dir := os.Getenv(faultDirEnv); dir != "" {
		runFaultModule(dir)
		os.Exit(0)
	}
}

func appendLine(dir, name string) {
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, "x")
}

func countLines(dir, name string) int {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return 0
	}
	return strings.Count(string(data), "\n")
}

func runFaultModule(dir string) {
	var spec faultSpec
	data, err := os.ReadFile(filepath.Join(dir, "spec.json"))
	if err != nil || json.Unmarshal(data, &spec) != nil {
		os.Exit(99)
	}
	appendLine(dir, "starts")
	start := countLines(dir, "starts")

	// A module leaked by a failing test must not outlive the test run for long.
	time.AfterFunc(90*time.Second, func() { os.Exit(98) })
	go func() {
		for {
			appendLine(dir, "beats")
			time.Sleep(25 * time.Millisecond)
		}
	}()

	armed := start >= spec.FromStart && !spec.pastLimit(start) && (!spec.OnlyFirst || start == 1)
	if armed && spec.On == onStartup {
		applyFault(dir, spec, "")
	}
	serveFaultModule(dir, spec, start, armed)
	handleEOF(dir, spec)
}

func serveFaultModule(dir string, spec faultSpec, start int, armed bool) {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	out := json.NewEncoder(os.Stdout)

	for in.Scan() {
		var req map[string]any
		if json.Unmarshal(in.Bytes(), &req) != nil {
			return
		}
		id, _ := req["id"].(string)
		method, _ := req["method"].(string)
		if armed && spec.On == method {
			applyFault(dir, spec, id)
			continue
		}
		_ = out.Encode(map[string]any{
			"protocol": wireProtocol,
			"id":       id,
			"result":   faultResult(spec, method, start),
		})
		if armed && spec.On == onAfterHandshake && method == "handshake" {
			applyFault(dir, spec, id)
		}
	}
}

func faultResult(spec faultSpec, method string, start int) any {
	switch method {
	case "handshake":
		id := "fault-harness"
		if start > 1 && !spec.pastLimit(start) && spec.LaterID != "" {
			id = spec.LaterID
		}
		return map[string]any{
			"harness": map[string]any{
				"schema_version": "1",
				"id":             id,
				"display_name":   "Fault Harness",
				"tools":          map[string]any{"shape": "list"},
				"paths": map[string]any{
					"agents": map[string]any{"supported": true, "project": ".fault/agents"},
				},
			},
		}
	case "tools":
		return map[string]any{"fields": []any{}, "resolutions": []any{}}
	case "frontmatter":
		return map[string]any{"set": []any{}, "remove": []any{}, "key_order": []any{}}
	case "target_path":
		return map[string]any{"path": ".fault/agents/a.md"}
	case "hook_plan":
		return map[string]any{"supported": false, "reason": "no hooks"}
	default:
		return map[string]any{"injections": map[string]any{}}
	}
}

// applyFault misbehaves as scripted. It returns only when the process stays alive.
func applyFault(dir string, spec faultSpec, id string) {
	reply := func(protocol string, fields map[string]any) {
		fields["protocol"] = protocol
		_ = json.NewEncoder(os.Stdout).Encode(fields)
	}
	current := wireProtocol
	switch spec.Fault {
	case "crash":
		if spec.StderrBytes > 0 {
			fmt.Fprint(os.Stderr, strings.Repeat("y", spec.StderrBytes))
		}
		if !spec.NoStderr {
			fmt.Fprintln(os.Stderr, stderrMarker)
		}
		appendLine(dir, "exiting")
		os.Exit(spec.ExitCode)
	case "hang":
		time.Sleep(time.Hour)
	case "text":
		fmt.Fprintln(os.Stdout, "this is not JSON {{{")
	case "array":
		fmt.Fprintln(os.Stdout, `[1,2,3]`)
	case "wrong-id":
		reply(current, map[string]any{"id": id + "-other", "result": map[string]any{}})
	case "no-id":
		reply(current, map[string]any{"result": map[string]any{}})
	case "protocol":
		reply("99.0", map[string]any{"id": id, "result": map[string]any{}})
	case "error":
		reply(current, map[string]any{"id": id, "error": map[string]any{"code": spec.Code, "message": spec.Message}})
	case "bad-result":
		reply(current, map[string]any{"id": id, "result": "not an object"})
	}
}

func handleEOF(dir string, spec faultSpec) {
	switch spec.OnEOF {
	case "slow-exit":
		time.Sleep(300 * time.Millisecond)
	case "ignore":
		time.Sleep(time.Hour)
	}
	appendLine(dir, "clean-exit")
}

// faultModule is the test's handle on one scripted module.
type faultModule struct {
	dir  string
	path string
}

func newTestFaultModule(t *testing.T, spec faultSpec) faultModule {
	t.Helper()
	dir := t.TempDir()
	data, err := json.Marshal(spec)
	if err != nil {
		t.Fatalf("marshal spec: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "spec.json"), data, 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	path := selfWrapper(t, dir, faultDirEnv)
	return faultModule{dir: dir, path: path}
}

func (f faultModule) new(t *testing.T, timeout time.Duration) (domain.ExternalHarnessModule, error) {
	t.Helper()
	return external.New(f.path, external.Options{Timeout: timeout})
}

// start returns a connected module that is closed when the test ends.
func (f faultModule) start(t *testing.T, timeout time.Duration) domain.ExternalHarnessModule {
	t.Helper()
	m, err := f.new(t, timeout)
	if err != nil {
		t.Fatalf("external.New: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return m
}

func (f faultModule) starts() int { return countLines(f.dir, "starts") }

func (f faultModule) exitedCleanly() bool { return countLines(f.dir, "clean-exit") > 0 }

// waitExiting waits until the module has announced its exit and had time to end.
func (f faultModule) waitExiting(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, err := os.Stat(filepath.Join(f.dir, "exiting"))
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrNotExist) || time.Now().After(deadline) {
			t.Fatalf("module did not exit: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Process teardown cannot be observed portably. Either way the expected error is the
	// same, so this only steers the failure towards the write.
	time.Sleep(500 * time.Millisecond)
}

// assertNotRunning fails when any module process is still writing heartbeats.
func (f faultModule) assertNotRunning(t *testing.T) {
	t.Helper()
	before := countLines(f.dir, "beats")
	time.Sleep(500 * time.Millisecond)
	if after := countLines(f.dir, "beats"); after != before {
		t.Errorf("module process is still running (%d heartbeats after it should have ended)", after-before)
	}
}

// moduleCall performs one request against a module.
type moduleCall func(domain.HarnessModule) error

var moduleCalls = map[string]moduleCall{
	"tools": func(m domain.HarnessModule) error {
		_, err := m.Tools(domain.ToolRequest{AgentKey: "a", Generic: []string{}})
		return err
	},
	"frontmatter": func(m domain.HarnessModule) error {
		_, err := m.Frontmatter(domain.FrontmatterRequest{AgentKey: "a"})
		return err
	},
	"target_path": func(m domain.HarnessModule) error {
		_, err := m.TargetPath(domain.TargetPathRequest{Kind: domain.ArtifactAgent, Key: "a", Scope: domain.ScopeProject})
		return err
	},
	"hook_plan": func(m domain.HarnessModule) error {
		_, err := m.HookPlan(domain.HookPlanRequest{Bundle: domain.HookBundle{Key: "h"}, Scope: domain.ScopeProject})
		return err
	},
}

// requireRequestError asserts that err names the request it happened on.
func requireRequestError(t *testing.T, err error, method string) *external.RequestError {
	t.Helper()
	if err == nil {
		t.Fatalf("request %q: got nil error, want a failure", method)
	}
	var reqErr *external.RequestError
	if !errors.As(err, &reqErr) {
		t.Fatalf("request %q: error is not a *external.RequestError: %v", method, err)
	}
	if reqErr.Method != method {
		t.Errorf("RequestError.Method = %q, want %q", reqErr.Method, method)
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%q", method)) {
		t.Errorf("error text does not name the request %q: %s", method, err)
	}
	return reqErr
}
