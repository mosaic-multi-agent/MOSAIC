package tui

// navigation_export_name_refresh_test.go verifies what a name entry leaves
// behind: an untouched entry records no name, screens opened afterwards show the
// new one, and the view the export started from keeps its place.

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const sourceName = "source label"

func TestExportName_AnUntouchedEntryDoesNotOverrideTheNameOfALaterSource(t *testing.T) {
	cases := map[string]func() *tuiFakeDigestStore{
		"named run":   namedStore,
		"unnamed run": func() *tuiFakeDigestStore { return newTestDigestStore(false) },
	}
	for title, newStore := range cases {
		t.Run(title, func(t *testing.T) {
			store := newStore()
			m := press(onSecondRun(t, store), "e")
			m = submitExport(t, m)
			store.digest.Aggregate.Runs[1].DisplayName = sourceName

			m = reload(t, m)

			assertOnScreen(t, m, screenRuns)
			assertShows(t, m, sourceName, oldName)
		})
	}
}

func TestExportName_AViewOpenedAfterwardsShowsTheNewName(t *testing.T) {
	for title, id := range perRunScreens() {
		t.Run(title, func(t *testing.T) {
			m := renameSecondRun(t, onSecondRun(t, namedStore()), newName)

			m = m.openRunView(exportRunB, id)

			assertOn(t, m, id)
			assertHeaderShows(t, m, newName, oldName)
		})
	}
}

func TestExportName_ASecondExportOffersTheNewName(t *testing.T) {
	m := renameSecondRun(t, onSecondRun(t, namedStore()), newName)

	m = press(m, "e")

	requireExportScreen(t, m)
	assertShows(t, m, newName, oldName)
	m = press(pressType(m, tea.KeyTab), "X")
	if got, changed := m.export.screen.DisplayName(); got != newName+"X" || !changed {
		t.Errorf("entry after typing X = %q (changed %v), want it to start from %q", got, changed, newName)
	}
}

// twoAgentStore is namedStore with two dispatches of different agent types in
// the second run, the later one running longer.
func twoAgentStore() *tuiFakeDigestStore {
	store := namedStore()
	run := &store.digest.Aggregate.Runs[1]
	start := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	add := func(kind string, length time.Duration) {
		actor := domain.ActorRef{Kind: domain.ActorAgentInstance, Instance: domain.AgentInstanceID(kind + "#1"), Type: kind}
		run.Agents = append(run.Agents, domain.ActorAggregate{
			Actor:       actor,
			Invocations: []domain.InvocationUsage{{Model: exportModel, Usage: domain.TokenUsage{Input: domain.Tokens(100)}}},
		})
		run.Activity.Invocations = append(run.Activity.Invocations, domain.Invocation{
			Actor: actor, State: domain.InvocationClosed, StatusCode: "SUCCESS",
			StartedAt: start, EndedAt: start.Add(length), EndEvents: 1,
		})
	}
	add("alpha", 10*time.Second)
	add("beta", 90*time.Second)
	return store
}

// dispatchRows are the table rows naming the two agents, in shown order and with
// their cursor mark.
func dispatchRows(m Model) []string {
	var rows []string
	for _, l := range strings.Split(m.View(), "\n") {
		if strings.Contains(l, "alpha#1") || strings.Contains(l, "beta#1") {
			rows = append(rows, strings.TrimRight(l, " "))
		}
	}
	return rows
}

// sortedWithCursorDown opens the dispatches view of the second run, changes its
// sort until the row order differs and moves the cursor down.
func sortedWithCursorDown(t *testing.T) Model {
	t.Helper()
	m := newExportModel(t, twoAgentStore()).openRunView(exportRunB, screens.ScreenRunDetail)
	initial := dispatchRows(m)
	if len(initial) != 2 {
		t.Fatalf("setup: agent rows = %q, want 2", initial)
	}
	for i := 0; i < 8 && !strings.Contains(dispatchRows(m)[0], "beta#1"); i++ {
		m = press(m, screens.KeySort)
	}
	m = press(press(m, "j"), "j")
	rows := dispatchRows(m)
	if !strings.Contains(rows[0], "beta#1") || slices.Equal(rows, initial) {
		t.Fatalf("setup: sort and cursor must differ from a fresh view: %q", rows)
	}
	return m
}

func TestExportName_ThePerRunViewKeepsItsSortAndCursor(t *testing.T) {
	m := sortedWithCursorDown(t)
	want := dispatchRows(m)

	m = renameSecondRun(t, m, newName)

	assertOn(t, m, screens.ScreenRunDetail)
	assertHeaderShows(t, m, newName, oldName)
	if got := dispatchRows(m); !slices.Equal(got, want) {
		t.Errorf("agent rows after the rename = %q, want %q", got, want)
	}
}

func TestExportName_TheQualityFindingsAreKept(t *testing.T) {
	store := namedStore()
	store.findings = []domain.Finding{{Kind: domain.FindingMalformedLine, Path: exportSource, Line: 3}}
	m := onSecondRun(t, store)
	if !strings.Contains(m.View(), "1 finding") {
		t.Fatalf("setup: the runs list must report the finding:\n%s", m.View())
	}

	m = renameSecondRun(t, m, newName)

	assertShows(t, m, "1 finding", oldName)
	if got := len(m.report.Quality.Findings); got != 1 {
		t.Errorf("findings of the shown report = %d, want 1", got)
	}
}
