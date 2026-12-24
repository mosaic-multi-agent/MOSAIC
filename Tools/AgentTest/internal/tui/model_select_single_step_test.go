package tui

// Tests that choosing models is a single step: the subject model only.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
)

func TestModelSelect_OneEnterReachesSuiteSelect(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)

	m, _ = safeUpdate(t, m, keyMsg("\r"))

	if m.Screen() != ScreenSuiteSelect {
		t.Errorf("Screen() after choosing the subject model = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}
}

func TestModelSelect_ScreenDoesNotMentionAStubModel(t *testing.T) {
	m := NewModel(newModelSelectOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToModelSelect(t, m)
	m, _ = safeUpdate(t, m, keyMsg("\r"))

	view := safeView(t, m)

	if strings.Contains(strings.ToLower(view), "stub model") {
		t.Errorf("view after choosing the subject model mentions a stub model:\n%s", view)
	}
}

// With several suites in a queue the model is chosen once and every suite's
// pre-flight receives it.
func TestModelSelect_SuiteQueue_EverySuiteGetsTheSubjectModel(t *testing.T) {
	want := twoModelCatalog()[0].IDs[1]
	var captured []preflight.Input
	o := newModelSelectOptions([]string{"alpha.yaml", "beta.yaml"}, newFakeSuiteRunner())
	o.Preflight = func(in preflight.Input) (preflight.Plan, authoring.Report) {
		captured = append(captured, in)
		return fixturePlan("suite-under-test"), authoring.Report{}
	}
	m := NewModel(o)
	m = advanceToModelSelect(t, m)
	m, _ = safeUpdate(t, m, keyType(tea.KeyDown))
	m, _ = safeUpdate(t, m, keyMsg("\r"))
	if m.Screen() != ScreenSuiteSelect {
		t.Fatalf("Screen() after choosing the subject model = %q, want %q", m.Screen(), ScreenSuiteSelect)
	}

	m = selectSuites(t, m, []int{0, 1})
	_, _ = driveQueuePreflight(t, m)

	if len(captured) != 2 {
		t.Fatalf("pre-flight called %d times, want once per queued suite", len(captured))
	}
	for _, in := range captured {
		if in.Overrides.SubjectModel != want {
			t.Errorf("suite %q: SubjectModel = %q, want %q", in.SuitePath, in.Overrides.SubjectModel, want)
		}
	}
}
