package claudecode_test

// Direct delivery is the adapter's only way of answering a dispatch: it
// rewrites no prompt, recovers no reply from a real subagent and links nothing
// by start order.

import (
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

// provisionedSettings provisions a sandbox without a logger bundle and returns
// the generated registration, which then holds the adapter's own hooks only.
func provisionedSettings(t *testing.T) claudecode.Settings {
	t.Helper()
	sb := newSandbox(t, t.TempDir())
	req := domain.ProvisionRequest{Sandbox: sb, InterceptorPath: "/abs/path/to/mosaic-agent-test", InterceptorArgs: []string{"intercept"}}
	if _, err := claudecode.New(claudecode.Options{}).Provision(testContext(), req); err != nil {
		t.Fatalf("Provision: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(sb.SubjectDir, claudecode.SettingsRelPath))
	if err != nil {
		t.Fatalf("reading generated settings: %v", err)
	}
	settings, err := claudecode.ParseFragment(string(data))
	if err != nil {
		t.Fatalf("parsing generated settings: %v", err)
	}
	return settings
}

func TestProvision_DispatchHooksAreSynchronousAndMatchTheDispatchTool(t *testing.T) {
	settings := provisionedSettings(t)

	for event, phase := range map[string]domain.InterceptionPhase{
		"PreToolUse":         domain.PhasePre,
		"PostToolUseFailure": domain.PhaseDispatchFailed,
	} {
		t.Run(event, func(t *testing.T) {
			matchers := settings.Hooks[event]
			if len(matchers) != 1 || matchers[0].Matcher != claudecode.InterceptedToolName || len(matchers[0].Hooks) != 1 {
				t.Fatalf("%s matchers = %+v, want one entry on %q", event, matchers, claudecode.InterceptedToolName)
			}
			entry := matchers[0].Hooks[0]
			if entry.Async != nil && *entry.Async {
				t.Errorf("%s entry is asynchronous, want synchronous", event)
			}
			if !containsAdjacent(entry.Args, "--phase", string(phase)) {
				t.Errorf("%s entry Args = %v, want --phase %q", event, entry.Args, phase)
			}
		})
	}
}

func TestProvision_RegistersNoHandbackHook(t *testing.T) {
	settings := provisionedSettings(t)

	for event, matchers := range settings.Hooks {
		for _, m := range matchers {
			if m.Matcher == "SubagentHandback" {
				t.Errorf("%s registers a hook on the subagent hand-back: %+v", event, m)
			}
		}
	}
}

func TestTranslateOutcome_UnknownKindIsRefused(t *testing.T) {
	a := newTestAdapter()

	native, err := a.TranslateOutcome(domain.InterceptionOutcome{
		Kind: domain.OutcomeKind("bogus"),
	}, preCall(t, a))

	if err == nil {
		t.Errorf("TranslateOutcome(unknown kind) = %s, want an error", native)
	}
}
