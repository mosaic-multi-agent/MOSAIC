package cli_test

// Selecting OpenCode V1 is refused with a message naming OpenCode V2 as the
// replacement. Other refused harnesses carry no such pointer.

import (
	"bytes"
	"context"
	"strings"
	"testing"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/preflight"
)

// runRefusedHarness runs "run suite.yaml --harness <id>" with id listed as
// refused and only claude-code offered, so V2 can appear on stderr only
// through the refusal itself.
func runRefusedHarness(t *testing.T, id string) (exit int, stderr string, anythingRan bool) {
	t.Helper()
	var out, errOut bytes.Buffer
	var preflightCalled bool
	pf := func(preflight.Input) (preflight.Plan, authoring.Report) {
		preflightCalled = true
		return preflight.Plan{}, authoring.Report{}
	}
	runner := &fakeSuiteRunner{}
	opts := baseOptions(&out, &errOut, pf, runner)
	opts.Harnesses = []commonharness.CLIHarness{{ID: "claude-code", Label: "Claude Code CLI"}}
	opts.UnsupportedHarnesses = []commonharness.CLIHarness{{ID: id, Label: "Refused CLI"}}

	exit = cli.Execute(context.Background(), []string{"run", "suite.yaml", "--harness", id}, opts)

	return exit, errOut.String(), preflightCalled || runner.wasCalled()
}

func TestRunCommand_OpenCodeV1_IsRefusedNamingOpenCodeV2(t *testing.T) {
	exit, stderr, anythingRan := runRefusedHarness(t, commonharness.HarnessIDOpenCode)

	if exit != cli.ExitUsage {
		t.Errorf("exit code = %d, want ExitUsage (%d)", exit, cli.ExitUsage)
	}
	if anythingRan {
		t.Error("pre-flight or the suite runner ran for a refused harness")
	}
	for _, want := range []string{`"opencode-v2"`, "OpenCode V2"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, want)
		}
	}
}

// Regression coverage: the replacement pointer belongs to V1 only.
func TestRunCommand_OtherRefusedHarness_DoesNotPointToOpenCodeV2(t *testing.T) {
	_, stderr, _ := runRefusedHarness(t, commonharness.HarnessIDCodex)

	if strings.Contains(stderr, "OpenCode V2") {
		t.Errorf("stderr = %q, must not name OpenCode V2 as a replacement for codex", stderr)
	}
}
