package cli_test

// Tests that a suite containing a definition with no workflow selection is
// refused by run and validate, through the real pre-flight, before anything is
// executed. Each refusal is paired with the same suite passing once the field
// is declared.

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/suitefixture"
)

// selectionSuite writes a two-definition suite whose first definition is
// written with the given workflows line.
func selectionSuite(t *testing.T, workflowsLine string) string {
	t.Helper()
	return suitefixture.Write(t, "s",
		suitefixture.Definition{Name: "under-test", WorkflowsLine: workflowsLine},
		suitefixture.Definition{Name: "other", WorkflowsLine: suitefixture.Declared},
	)
}

// executeSelection runs a command against suitePath with everything else a run
// needs supplied.
func executeSelection(t *testing.T, suitePath string, args ...string) (int, string, *fakeSuiteFactory) {
	t.Helper()
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	opts, factory := realPreflightOptions(t, stdout, stderr)
	argv := append([]string{args[0], suitePath, "--subject-model", "chosen-subject"}, args[1:]...)

	got := cli.Execute(context.Background(), argv, opts)

	return got, stderr.String(), factory
}

func assertRefused(t *testing.T, got int, stderr string, factory *fakeSuiteFactory) {
	t.Helper()
	if got != cli.ExitPreflight {
		t.Errorf("exit code = %d, want ExitPreflight (%d)\nstderr: %s", got, cli.ExitPreflight, stderr)
	}
	for _, want := range []string{suitefixture.DefinitionFile("under-test"), "subject.workflows"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr does not mention %q:\n%s", want, stderr)
		}
	}
	if factory.callCount() != 0 {
		t.Errorf("suite factory called %d time(s), want 0", factory.callCount())
	}
	if factory.runner.(*fakeSuiteRunner).wasCalled() {
		t.Error("suite runner invoked for a suite with a definition lacking the selection")
	}
}

func TestRunCommand_WorkflowSelectionMissing_RefusedAndNothingExecutes(t *testing.T) {
	got, stderr, factory := executeSelection(t, selectionSuite(t, suitefixture.Missing), "run")

	assertRefused(t, got, stderr, factory)
}

func TestRunCommand_WorkflowSelectionMissingOnExcludedTest_StillRefused(t *testing.T) {
	got, stderr, factory := executeSelection(t, selectionSuite(t, suitefixture.Missing), "run", "--tests", "other")

	assertRefused(t, got, stderr, factory)
}

func TestValidateCommand_WorkflowSelectionMissing_ReportsIt(t *testing.T) {
	got, stderr, factory := executeSelection(t, selectionSuite(t, suitefixture.Missing), "validate")

	assertRefused(t, got, stderr, factory)
}

func TestRunCommand_WorkflowSelectionDeclared_Runs(t *testing.T) {
	cases := map[string][]string{
		"whole suite": {"run"},
		"filtered":    {"run", "--tests", "other"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			got, stderr, factory := executeSelection(t, selectionSuite(t, suitefixture.Declared), args...)

			if got == cli.ExitPreflight {
				t.Fatalf("a suite with every selection declared was refused:\n%s", stderr)
			}
			if !factory.runner.(*fakeSuiteRunner).wasCalled() {
				t.Errorf("suite runner was not invoked:\n%s", stderr)
			}
		})
	}
}

func TestValidateCommand_WorkflowSelectionDeclared_Passes(t *testing.T) {
	got, stderr, _ := executeSelection(t, selectionSuite(t, suitefixture.Declared), "validate")

	if got != cli.ExitSuccess {
		t.Errorf("exit code = %d, want ExitSuccess (%d)\nstderr: %s", got, cli.ExitSuccess, stderr)
	}
}
