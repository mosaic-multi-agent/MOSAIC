package main

// Helpers for the tests that run the interceptor commands exactly as the tool
// registers them: the sandbox is provisioned by the real runner with a real
// adapter, the commands are read out of the generated files, and nothing is
// added to or removed from their arguments.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
	"mosaic-agent-test/internal/harness/opencodev2"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/runner"
	"mosaic-agent-test/internal/workspace"
)

// registeredCommand is one command as a harness would invoke it.
type registeredCommand struct {
	executable string
	args       []string
}

// registeredCommands holds the command of each interception moment.
type registeredCommands map[domain.InterceptionPhase]registeredCommand

// registeredHarness is what differs between the two harnesses: how to build the
// adapter, where the commands are registered, and what a dispatch looks like.
type registeredHarness struct {
	name       string
	newAdapter func(runner.Request) domain.HarnessAdapter
	read       func(t *testing.T, sb domain.Sandbox) registeredCommands
	prePayload func(t *testing.T, callID, agent, prompt string) []byte
	// releasePayload asks for the reply of an accepted dispatch; failedPayload
	// reports that the harness could not start it.
	releasePayload func(t *testing.T, callID, agent string) []byte
	failedPayload  func(t *testing.T, callID, agent string) []byte
}

func registeredHarnesses() []registeredHarness {
	return []registeredHarness{
		{
			name: claudecode.HarnessID,
			newAdapter: func(req runner.Request) domain.HarnessAdapter {
				return newTestDefinedSubjectAdapter(req)
			},
			read:           readClaudeCodeCommands,
			prePayload:     claudeCodePrePayload,
			releasePayload: claudeCodeReleasePayload,
			failedPayload:  claudeCodeFailedPayload,
		},
		{
			name: opencodev2.HarnessID,
			newAdapter: func(runner.Request) domain.HarnessAdapter {
				return opencodev2.New(opencodev2.Options{})
			},
			read:           readOpenCodeV2Commands,
			prePayload:     openCodeV2PrePayload,
			releasePayload: openCodeV2ReleasePayload,
			failedPayload:  openCodeV2FailedPayload,
		},
	}
}

func readClaudeCodeCommands(t *testing.T, sb domain.Sandbox) registeredCommands {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(sb.SubjectDir, claudecode.SettingsRelPath))
	if err != nil {
		t.Fatalf("reading generated settings.json: %v", err)
	}
	settings, err := claudecode.ParseFragment(string(raw))
	if err != nil {
		t.Fatalf("parsing generated settings.json: %v", err)
	}
	commands := registeredCommands{}
	for event, phase := range map[string]domain.InterceptionPhase{
		"PreToolUse":         domain.PhasePre,
		"PostToolUseFailure": domain.PhaseDispatchFailed,
	} {
		entries := settings.Hooks[event]
		if len(entries) == 0 || len(entries[0].Hooks) == 0 {
			t.Fatalf("generated settings.json has no %s entry: %s", event, raw)
		}
		hook := entries[0].Hooks[0]
		commands[phase] = registeredCommand{executable: hook.Command, args: hook.Args}
	}
	commands[domain.PhaseRelease] = readReleaseCommand(t, sb)
	return commands
}

// readReleaseCommand reads the release command out of the generated mod.
func readReleaseCommand(t *testing.T, sb domain.Sandbox) registeredCommand {
	t.Helper()
	path := filepath.Join(sb.ControlDir, "relay", "hooks", "register.ts")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading generated register.ts: %v", err)
	}
	const prefix = "const RELEASE_ARGV = "
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		var argv []string
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, prefix)), &argv); err != nil || len(argv) == 0 {
			t.Fatalf("decoding %q: %v", line, err)
		}
		return registeredCommand{executable: argv[0], args: argv[1:]}
	}
	t.Fatalf("no %q line in %s", prefix, path)
	return registeredCommand{}
}

// readOpenCodeV2Commands reads the three command literals of the generated
// plugin and files each under the phase it names itself.
func readOpenCodeV2Commands(t *testing.T, sb domain.Sandbox) registeredCommands {
	t.Helper()
	path := filepath.Join(sb.SubjectDir, filepath.FromSlash(opencodev2.PluginsRelDir), opencodev2.PluginFileName)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading generated interceptor plugin: %v", err)
	}
	commands := registeredCommands{}
	parts := strings.Split(string(raw), "{ executable: ")
	for _, part := range parts[1:] {
		var command registeredCommand
		dec := json.NewDecoder(strings.NewReader(part))
		if err := dec.Decode(&command.executable); err != nil {
			t.Fatalf("decoding a command executable: %v", err)
		}
		rest := strings.TrimPrefix(part[dec.InputOffset():], ", args: ")
		if err := json.NewDecoder(strings.NewReader(rest)).Decode(&command.args); err != nil {
			t.Fatalf("decoding command args: %v", err)
		}
		commands[domain.InterceptionPhase(flagValue(t, command.args, "--phase"))] = command
	}
	if len(commands) != 3 {
		t.Fatalf("generated plugin holds %d commands, want 3", len(commands))
	}
	return commands
}

func marshalPayload(t *testing.T, payload any) []byte {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("encoding the payload: %v", err)
	}
	return data
}

func claudeCodePrePayload(t *testing.T, callID, agent, prompt string) []byte {
	t.Helper()
	return marshalPayload(t, map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       claudecode.NativeDispatchToolName,
		"tool_use_id":     callID,
		"tool_input":      map[string]string{"subagent_type": agent, "prompt": prompt},
	})
}

func openCodeV2PrePayload(t *testing.T, callID, agent, prompt string) []byte {
	t.Helper()
	return marshalPayload(t, map[string]any{
		"hook_event_name": "execute.before",
		"tool":            "subagent",
		"sessionID":       "ses_p",
		"agent":           "orchestrator",
		"messageID":       "msg_1",
		"id":              callID,
		"input":           map[string]string{"agent": agent, "description": "d", "prompt": prompt},
	})
}

func claudeCodeReleasePayload(t *testing.T, callID, agent string) []byte {
	t.Helper()
	return marshalPayload(t, map[string]string{"tool_use_id": callID, "agent_id": "agent-" + callID, "agent_type": agent})
}

func claudeCodeFailedPayload(t *testing.T, callID, agent string) []byte {
	t.Helper()
	return marshalPayload(t, map[string]any{
		"hook_event_name": "PostToolUseFailure",
		"tool_name":       claudecode.NativeDispatchToolName,
		"tool_use_id":     callID,
		"tool_input":      map[string]string{"subagent_type": agent, "prompt": "do the work"},
		"error":           "rejected",
	})
}

func openCodeV2ReleasePayload(t *testing.T, callID, _ string) []byte {
	t.Helper()
	return marshalPayload(t, map[string]string{"hook_event_name": "subagent.release", "id": callID})
}

func openCodeV2FailedPayload(t *testing.T, callID, _ string) []byte {
	t.Helper()
	return marshalPayload(t, map[string]string{"hook_event_name": "subagent.failed", "id": callID, "reason": "rejected"})
}

// stubDispatch is one stubbed dispatch and the single file its stub declares.
type stubDispatch struct {
	agent        string
	declaredPath string // relative to the subject folder, run ID already filled in
}

// newStubDispatch declares a file in the run folder, named after the agent.
func newStubDispatch(runID, agent string) stubDispatch {
	return stubDispatch{agent: agent, declaredPath: "Orchestration-" + runID + "/" + agent + "-output.md"}
}

// stubbedRequest is a runner request whose registry matches every dispatch.
func stubbedRequest(testID string, agents ...string) (runner.Request, []stubDispatch) {
	req := minimalRunnerRequest(testID)
	registry := domain.StubRegistry{SchemaVersion: 1, TestID: testID, OnUnmatched: domain.UnmatchedHalt}
	var dispatches []stubDispatch
	for _, agent := range agents {
		dispatch := newStubDispatch(req.Key.RunID, agent)
		dispatches = append(dispatches, dispatch)
		registry.Stubs = append(registry.Stubs, domain.Stub{
			Match: domain.StubMatch{
				Identity:   domain.CollaboratorIdentity{ToolName: domain.DispatchToolName, AgentIdentity: agent},
				Invocation: 1,
			},
			Response: json.RawMessage(`{"status_code":"SUCCESS"}`),
			SideEffects: []domain.FileEffect{{
				Path:    "Orchestration-" + domain.RunIDPlaceholder + "/" + agent + "-output.md",
				Content: "written by the stub",
			}},
		})
	}
	req.Test.Registry = registry
	return req, dispatches
}

// inProvisionedSandbox runs req through the real runner with the harness's real
// adapter, registering the built binary, and calls inspect while the sandbox
// exists. The sandbox handed to inspect has full paths; a relative workspace
// root is resolved against the current directory of the test.
func inProvisionedSandbox(t *testing.T, h registeredHarness, workspaceRoot string, req runner.Request, inspect func(domain.Sandbox)) {
	t.Helper()
	deps := realAdapterRunnerDeps(t, h.newAdapter(req), "")
	deps.SelfPath = buildVersionBinary(t)
	deps.Workspaces = workspace.NewManager(workspaceRoot, deps.Clock)

	inspected := false
	deps.Launcher = capturingLauncher{fn: func(_ context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		inspected = true
		subject, err := filepath.Abs(plan.WorkingDir)
		if err != nil {
			t.Errorf("resolving the subject folder: %v", err)
		} else {
			inspect(domain.Sandbox{
				Key:        req.Key,
				Root:       filepath.Dir(subject),
				SubjectDir: subject,
				ControlDir: filepath.Join(filepath.Dir(subject), "control"),
			})
		}
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}}

	if _, err := runner.Run(context.Background(), deps, req, nil); err != nil {
		t.Fatalf("runner.Run returned unexpected error: %v", err)
	}
	if !inspected {
		t.Fatal("the subject was never launched, so nothing was checked")
	}
}

// writePluginMarker leaves the proof the harness plugin would leave.
func writePluginMarker(t *testing.T, sb domain.Sandbox) {
	t.Helper()
	writeDocument(t, filepath.Join(sb.ControlDir, "plugin-active.json"),
		map[string]any{"run_id": sb.Key.RunID, "attached": true})
}

// commandResult is what one run of a registered command produced.
type commandResult struct {
	stdout, stderr string
	err            error
}

// runRegisteredCommand runs command unmodified as a process started in dir. It
// does not touch testing.T, so it may be called from several goroutines.
func runRegisteredCommand(command registeredCommand, dir string, payload []byte) commandResult {
	cmd := exec.Command(command.executable, command.args...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return commandResult{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

// assertAccepted checks that the dispatch was not refused.
func assertAccepted(t *testing.T, result commandResult) {
	t.Helper()
	if result.err != nil {
		t.Errorf("registered command failed: %v; stderr=%s", result.err, result.stderr)
	}
	if strings.Contains(result.stdout, interceptor.RefusalText) || strings.Contains(result.stdout, `"deny"`) {
		t.Errorf("dispatch was refused: stdout=%s stderr=%s", result.stdout, result.stderr)
	}
}

// filesNamed lists every file called name below any of the roots, once each.
func filesNamed(t *testing.T, name string, roots ...string) []string {
	t.Helper()
	var found []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			if !entry.IsDir() && entry.Name() == name && !slices.Contains(found, path) {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("searching %s: %v", root, err)
		}
	}
	return found
}

// assertOnlyAtDeclaredPath checks that the dispatch's file exists at its
// declared path below the subject folder and nowhere else in the sandbox or
// below the extra folders.
func assertOnlyAtDeclaredPath(t *testing.T, sb domain.Sandbox, dispatch stubDispatch, extra ...string) {
	t.Helper()
	want := filepath.Join(sb.SubjectDir, filepath.FromSlash(dispatch.declaredPath))
	roots := append([]string{sb.Root}, extra...)
	found := filesNamed(t, filepath.Base(want), roots...)
	if len(found) != 1 || found[0] != want {
		t.Errorf("files written for %s = %q, want exactly %q", dispatch.agent, found, want)
	}
}
