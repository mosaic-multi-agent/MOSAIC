package tui

// Tests that a queue containing a suite with a definition that has no workflow
// selection starts no suite at all, through the real pre-flight, and that the
// user is shown why.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/suitefixture"
)

// startSelectionQueue queues a sound suite followed by a second suite whose
// definition is written with workflowsLine, chooses a subject model, and drives
// the queue through pre-flight.
func startSelectionQueue(t *testing.T, workflowsLine string) (Model, *fakeSuiteRunner, string, tea.Cmd) {
	t.Helper()
	sound := suitefixture.Write(t, "sound",
		suitefixture.Definition{Name: "fine", WorkflowsLine: suitefixture.Declared})
	second := suitefixture.Write(t, "second",
		suitefixture.Definition{Name: "under-test", WorkflowsLine: workflowsLine})

	runner := newFakeSuiteRunner()
	o := newModelSelectOptions([]string{sound, second}, runner)
	o.Preflight = realPreflight(t)

	m := NewModel(o)
	m = advanceToModelSelect(t, m)
	m = advanceThroughModelSelect(t, m)
	m = selectSuites(t, m, []int{0, 1})
	m, cmd := driveQueuePreflight(t, m)
	return m, runner, second, cmd
}

func TestSubjectSelection_QueueWithMissingWorkflowSelection_StartsNoSuite(t *testing.T) {
	m, runner, faultyPath, _ := startSelectionQueue(t, suitefixture.Missing)

	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() = %q, want %q; no suite in the queue may start", m.Screen(), ScreenSuiteSelect)
	}
	runner.mu.Lock()
	called := runner.called
	runner.mu.Unlock()
	if called {
		t.Error("suite runner was invoked although a queued suite lacks a selection")
	}
	_, body, shown := m.FailureDetail()
	if !shown {
		t.Fatal("FailureDetail() shown = false; the user must see the error")
	}
	for _, want := range []string{faultyPath, suitefixture.DefinitionFile("under-test"), "subject.workflows"} {
		if !strings.Contains(body, want) {
			t.Errorf("failure detail does not mention %q:\n%s", want, body)
		}
	}
}

func TestSubjectSelection_QueueWithEveryWorkflowSelectionDeclared_Starts(t *testing.T) {
	m, runner, _, cmd := startSelectionQueue(t, suitefixture.Declared)

	if m.Screen() != ScreenProgress {
		_, body, _ := m.FailureDetail()
		t.Fatalf("Screen() = %q, want %q; failure detail:\n%s", m.Screen(), ScreenProgress, body)
	}
	if cmd == nil {
		t.Fatal("no command returned to start the first suite")
	}
	runCmd(t, cmd)
	runner.mu.Lock()
	called := runner.called
	runner.mu.Unlock()
	if !called {
		t.Error("suite runner was not invoked for a queue with every selection declared")
	}
}
