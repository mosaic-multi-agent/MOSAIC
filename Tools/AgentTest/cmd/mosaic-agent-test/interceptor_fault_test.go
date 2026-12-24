package main

// The interceptor route when the tool itself fails before or around the shell:
// the dispatch is refused, the cause is recorded, and a call that cannot be
// answered at all exits 2 with only the neutral text on stderr.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
)

const neutralRefusal = "This operation could not be completed."

const faultPrePayload = `{"hook_event_name":"execute.before","tool":"subagent","sessionID":"ses_p","agent":"orchestrator","messageID":"msg_1","id":"call_1","input":{"agent":"worker","description":"d","prompt":"{\"agent_instance_id\":\"worker#1\",\"run_id\":\"run-1\",\"task_description\":\"do the work\",\"input_artifacts\":[],\"output_artifacts\":[]}"}}`

// flagValue returns the value following name in args.
func flagValue(t *testing.T, args []string, name string) string {
	t.Helper()
	for i := 0; i+1 < len(args); i++ {
		if args[i] == name {
			return args[i+1]
		}
	}
	t.Fatalf("no %s in %v", name, args)
	return ""
}

func writeDocument(t *testing.T, path string, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// preparedRoute is a control directory as setup leaves it.
func preparedRoute(t *testing.T) (args []string, sb domain.Sandbox) {
	t.Helper()
	args = interceptArgs(t, "opencode-v2", "pre")
	sb = domain.Sandbox{ControlDir: flagValue(t, args, "--control-dir")}
	writeDocument(t, sb.ActiveRegistryPath(), domain.StubRegistry{
		SchemaVersion:   1,
		TestID:          "example",
		OnUnmatched:     domain.UnmatchedGenericResponse,
		GenericResponse: json.RawMessage(`{"status_code":"SUCCESS"}`),
	})
	writeDocument(t, sb.ParallelGroupsPath(), []domain.ParallelGroup{})
	if err := runstate.NewStore(sb.ControlDir, systemClock{}).Initialize(domain.RunState{
		SchemaVersion:        1,
		TestID:               "example",
		RunNumber:            1,
		RunID:                "run-1",
		CollaboratorCounters: map[string]int{},
	}); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	// The plugin's proof that it is active in this run.
	writeDocument(t, filepath.Join(sb.ControlDir, "plugin-active.json"),
		map[string]any{"run_id": "run-1", "attached": true})
	return args, sb
}

func decisionOf(t *testing.T, stdout []byte) (decision, reason string) {
	t.Helper()
	var reply struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(stdout, &reply); err != nil {
		t.Fatalf("stdout = %q, want a JSON reply: %v", stdout, err)
	}
	return reply.Decision, reply.Reason
}

func routeFaults(t *testing.T, sb domain.Sandbox) []domain.LogRecord {
	t.Helper()
	records, _, err := invlog.NewLog(sb.InvocationLogPath()).Read()
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("reading log: %v", err)
	}
	var out []domain.LogRecord
	for _, r := range records {
		if r.Kind == domain.RecordRun && r.Event == domain.RunEventInfrastructureFault {
			out = append(out, r)
		}
	}
	return out
}

func TestInterceptRoute_PreparedControlDirectoryIsNotRefused(t *testing.T) {
	args, sb := preparedRoute(t)

	code, stdout, stderr := runInterceptWith(t, args, faultPrePayload)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
	}
	if decision, reason := decisionOf(t, stdout); decision == "deny" {
		t.Errorf("healthy dispatch denied: %q", reason)
	}
	if faults := routeFaults(t, sb); len(faults) != 0 {
		t.Errorf("faults = %+v, want none", faults)
	}
}

func TestInterceptRoute_MissingOrUnreadableSetupRefusesAndRecordsTheCause(t *testing.T) {
	remove := func(path string) error { return os.Remove(path) }
	corrupt := func(path string) error { return os.WriteFile(path, []byte("{broken"), 0o644) }
	cases := []struct {
		name   string
		path   func(domain.Sandbox) string
		damage func(string) error
		cause  string
	}{
		{"registry missing", domain.Sandbox.ActiveRegistryPath, remove, "registry"},
		{"registry unreadable", domain.Sandbox.ActiveRegistryPath, corrupt, "registry"},
		{"groups missing", domain.Sandbox.ParallelGroupsPath, remove, "groups"},
		{"groups unreadable", domain.Sandbox.ParallelGroupsPath, corrupt, "groups"},
		{"run state unreadable", func(sb domain.Sandbox) string {
			return sb.ControlDir + string(os.PathSeparator) + domain.StateFileName
		}, corrupt, "state"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args, sb := preparedRoute(t)
			if err := tc.damage(tc.path(sb)); err != nil {
				t.Fatalf("breaking setup: %v", err)
			}

			code, stdout, stderr := runInterceptWith(t, args, faultPrePayload)

			if code != 0 {
				t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
			}
			decision, reason := decisionOf(t, stdout)
			if decision != "deny" || reason != neutralRefusal {
				t.Errorf("reply = %q %q, want deny %q", decision, reason, neutralRefusal)
			}
			faults := routeFaults(t, sb)
			if len(faults) != 1 || !strings.Contains(strings.ToLower(faults[0].Detail), tc.cause) {
				t.Errorf("faults = %+v, want one naming %q", faults, tc.cause)
			}
		})
	}
}

func TestInterceptRoute_PluginWithoutProofRefusesTheDispatch(t *testing.T) {
	cases := map[string]map[string]any{
		"marker missing": nil,
		"not attached":   {"run_id": "run-1", "attached": false},
		"another run":    {"run_id": "run-0", "attached": true},
	}
	for name, marker := range cases {
		t.Run(name, func(t *testing.T) {
			args, sb := preparedRoute(t)
			path := filepath.Join(sb.ControlDir, "plugin-active.json")
			if marker != nil {
				writeDocument(t, path, marker)
			} else if err := os.Remove(path); err != nil {
				t.Fatalf("removing the marker: %v", err)
			}

			code, stdout, stderr := runInterceptWith(t, args, faultPrePayload)

			if code != 0 {
				t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
			}
			if decision, reason := decisionOf(t, stdout); decision != "deny" {
				t.Errorf("reply = %q %q, want deny", decision, reason)
			}
			faults := routeFaults(t, sb)
			if len(faults) != 1 || !strings.Contains(strings.ToLower(faults[0].Detail), "plugin") {
				t.Errorf("faults = %+v, want one naming the plugin", faults)
			}
			if _, err := os.Stat(sb.InfrastructureStopPath()); err != nil {
				t.Errorf("no stop file: %v", err)
			}
		})
	}
}

func TestInterceptRoute_UnreadablePayloadRefuses(t *testing.T) {
	args, sb := preparedRoute(t)

	code, stdout, stderr := runInterceptWith(t, args, "not json {{{")

	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr=%s", code, stderr)
	}
	if decision, reason := decisionOf(t, stdout); decision != "deny" || reason != neutralRefusal {
		t.Errorf("reply = %q %q, want deny %q", decision, reason, neutralRefusal)
	}
	if len(routeFaults(t, sb)) != 1 {
		t.Error("want one recorded fault")
	}
}

func TestInterceptRoute_CallThatCannotBeAnsweredExitsTwoWithOnlyTheNeutralText(t *testing.T) {
	base := func(phase, harness string) []string { return interceptArgs(t, harness, phase) }
	cases := map[string][]string{
		"unknown harness, pre":     base("pre", "no-such-harness"),
		"unknown harness, release": base("release", "no-such-harness"),
		"missing control dir":      {"--harness", "opencode-v2", "--phase", "pre"},
		"unknown flag":             append(base("pre", "opencode-v2"), "--no-such-flag"),
		"wait hold out of range":   append(base("release", "opencode-v2"), "--wait-hold", "2s"),
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runInterceptWith(t, args, faultPrePayload)

			if code != 2 {
				t.Errorf("exit code = %d, want 2", code)
			}
			if len(stdout) != 0 {
				t.Errorf("stdout = %q, want no answer", stdout)
			}
			if got := strings.TrimSpace(string(stderr)); got != neutralRefusal {
				t.Errorf("stderr = %q, want only %q", got, neutralRefusal)
			}
		})
	}
}

func TestInterceptRoute_UnknownHarnessRecordsTheCause(t *testing.T) {
	args := interceptArgs(t, "no-such-harness", "pre")
	sb := domain.Sandbox{ControlDir: flagValue(t, args, "--control-dir")}

	runInterceptWith(t, args, faultPrePayload)

	faults := routeFaults(t, sb)
	if len(faults) != 1 || !strings.Contains(faults[0].Detail, "no-such-harness") {
		t.Errorf("faults = %+v, want one naming the harness", faults)
	}
}

func TestInterceptRoute_UnanswerableObservationCallsExitZeroAndOnlyDispatchFailedRecords(t *testing.T) {
	cases := map[string]int{
		"dispatch_failed": 1,
		"post":            0,
		"completion":      0,
		"agent_start":     0,
	}
	for phase, wantFaults := range cases {
		t.Run(phase, func(t *testing.T) {
			args := interceptArgs(t, "no-such-harness", phase)
			sb := domain.Sandbox{ControlDir: flagValue(t, args, "--control-dir")}

			code, _, _ := runInterceptWith(t, args, faultPrePayload)

			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if faults := routeFaults(t, sb); len(faults) != wantFaults {
				t.Errorf("faults = %+v, want %d", faults, wantFaults)
			}
		})
	}
}
