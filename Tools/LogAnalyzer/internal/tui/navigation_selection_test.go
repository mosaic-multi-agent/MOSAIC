package tui

// The selection of runs through the model: Across runs covers it, and it lasts
// until another source is loaded.

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const selectionRunC = "20260103T000000Z-cccc"

// threeRunStore has three runs; the second carries oldName and one dispatch
// that returned SUCCESS.
func threeRunStore() *tuiFakeDigestStore {
	store := namedStore()
	run := &store.digest.Aggregate.Runs[1]
	start := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	actor := domain.ActorRef{Kind: domain.ActorAgentInstance, Instance: "alpha#1", Type: "alpha"}
	run.Agents = append(run.Agents, domain.ActorAggregate{
		Actor:       actor,
		Invocations: []domain.InvocationUsage{{Model: exportModel, Usage: domain.TokenUsage{Input: domain.Tokens(100)}}},
	})
	run.Activity.Invocations = append(run.Activity.Invocations, domain.Invocation{
		Actor: actor, State: domain.InvocationClosed, StatusCode: "SUCCESS",
		StartedAt: start, EndedAt: start.Add(time.Second), EndEvents: 1,
	})
	store.digest.Aggregate.Runs = append(store.digest.Aggregate.Runs, exportTestRun(selectionRunC))
	return store
}

// highlight moves the runs list cursor to the run with the given id.
func highlight(t *testing.T, m Model, id string) Model {
	t.Helper()
	for range 3 {
		m = press(m, "k")
	}
	for range 3 {
		if m.runsScreen.SelectedRunID() == id {
			return m
		}
		m = press(m, "j")
	}
	if got := m.runsScreen.SelectedRunID(); got != id {
		t.Fatalf("setup: highlighted run = %q, want %q", got, id)
	}
	return m
}

// selectSecondRun is the runs list with exportRunB selected and highlighted.
func selectSecondRun(t *testing.T) Model {
	t.Helper()
	m := press(highlight(t, newExportModel(t, threeRunStore()), exportRunB), screens.KeySelectRun)
	assertSelected(t, m, exportRunB)
	return m
}

func assertSelected(t *testing.T, m Model, want ...string) {
	t.Helper()
	if got := m.runsScreen.SelectionIDs(); !slices.Equal(got, want) {
		t.Errorf("selected runs = %v, want %v", got, want)
	}
}

// assertCovers checks the coverage statement and which runs the page lists.
func assertCovers(t *testing.T, m Model, statement string, listed, unlisted []string) {
	t.Helper()
	assertOn(t, m, screens.ScreenAcrossRuns)
	view := m.View()
	if header := nameHeader(m); !strings.Contains(header, statement) {
		t.Errorf("header must state %q: %q", statement, header)
	}
	for _, id := range listed {
		if !strings.Contains(view, id) {
			t.Errorf("across runs must list %s\n%s", id, view)
		}
	}
	for _, id := range unlisted {
		if strings.Contains(view, id) {
			t.Errorf("across runs must not list %s\n%s", id, view)
		}
	}
}

func TestSelection_AcrossRunsCoversTheSelectedRuns(t *testing.T) {
	m := press(selectSecondRun(t), screens.KeyAcrossRuns)

	// The second run is shown by its name.
	assertCovers(t, m, "1 of 3 runs", []string{oldName, "alpha", "SUCCESS", "100%"}, []string{exportRunA, selectionRunC})

	m = press(m, screens.KeyToggleView)
	if header := nameHeader(m); !strings.Contains(header, "1 of 3 runs") {
		t.Errorf("the reasons page must state the coverage: %q", header)
	}
}

func TestSelection_AcrossRunsCoversAllRunsWithoutASelection(t *testing.T) {
	m := press(newExportModel(t, threeRunStore()), screens.KeyAcrossRuns)

	assertCovers(t, m, "3 runs", []string{exportRunA, oldName, selectionRunC}, []string{" of 3"})
}

func TestSelection_AcrossRunsFollowsAClearedSelection(t *testing.T) {
	m := press(selectSecondRun(t), screens.KeyAcrossRuns)
	m = pressType(m, tea.KeyEsc)

	m = press(press(m, screens.KeyClearSelection), screens.KeyAcrossRuns)

	assertCovers(t, m, "3 runs", []string{exportRunA, oldName, selectionRunC}, []string{" of 3"})
}

func TestSelection_IsKeptAndItsFiguresFollowARepricing(t *testing.T) {
	m := selectSecondRun(t)
	repriced := m.report
	repriced.Runs = slices.Clone(m.report.Runs)
	for i := range repriced.Runs {
		if repriced.Runs[i].Run.ID == exportRunB {
			repriced.Runs[i].Totals.Money = domain.CategoryMoney{
				Total: domain.KnownMoney(domain.Money(123_450_000_000)), Complete: true,
			}
		}
	}
	updated, _ := m.Update(pricingEditDoneMsg{result: app.PricingEditResult{Outcome: app.PricingEditSaved, Report: repriced}})
	m = asModel(updated)

	assertSelected(t, m, exportRunB)
	m = press(m, screens.KeyAcrossRuns)

	assertCovers(t, m, "1 of 3 runs", []string{"$123.45"}, []string{exportRunA})
}

func TestSelection_IsKeptAfterOpeningARun(t *testing.T) {
	m := pressType(selectSecondRun(t), tea.KeyEnter)
	assertOn(t, m, screens.ScreenRunDetail)

	m = pressType(m, tea.KeyEsc)

	assertSelected(t, m, exportRunB)
}

func TestSelection_IsKeptAfterAnExport(t *testing.T) {
	cases := map[string]func(t *testing.T, m Model) Model{
		"written": func(t *testing.T, m Model) Model { return submitExport(t, press(m, "e")) },
		"all runs written": func(t *testing.T, m Model) Model {
			return submitExport(t, press(m, "E"))
		},
		"cancelled": func(t *testing.T, m Model) Model { return pressType(press(m, "e"), tea.KeyEsc) },
	}
	for name, export := range cases {
		t.Run(name, func(t *testing.T) {
			m := export(t, selectSecondRun(t))

			assertOnScreen(t, m, screenRuns)
			assertSelected(t, m, exportRunB)
		})
	}
}

func TestSelection_IsKeptAfterANameChange(t *testing.T) {
	m := press(highlight(t, selectSecondRun(t), exportRunA), screens.KeySelectRun)
	m = highlight(t, m, exportRunB)

	m = renameSecondRun(t, m, newName)

	assertShows(t, m, newName, oldName)
	assertSelected(t, m, exportRunA, exportRunB)
}

func TestSelection_IsKeptWhenTheSourcePromptIsLeftWithoutLoading(t *testing.T) {
	m := press(selectSecondRun(t), "s")
	assertOn(t, m, screens.ScreenSource)

	m = pressType(m, tea.KeyEsc)

	assertOnScreen(t, m, screenRuns)
	assertSelected(t, m, exportRunB)
}

func TestSelection_IsClearedByLoadingASource(t *testing.T) {
	m := selectSecondRun(t)

	m = reload(t, m)

	assertOnScreen(t, m, screenRuns)
	assertSelected(t, m)
	m = press(m, screens.KeyAcrossRuns)
	assertCovers(t, m, "3 runs", []string{exportRunA, selectionRunC}, []string{" of 3"})
}

func TestSelection_TheComparisonOfTwoMarkedRunsWorksBesideIt(t *testing.T) {
	m := press(highlight(t, selectSecondRun(t), exportRunA), screens.KeyMarkRun)
	m = highlight(t, m, selectionRunC)
	m = press(press(m, screens.KeyMarkRun), screens.KeyCompare)

	assertOn(t, m, screens.ScreenCompare)
	view := m.View()
	for _, id := range []string{exportRunA, selectionRunC} {
		if !strings.Contains(view, id) {
			t.Errorf("comparison must show the marked run %s\n%s", id, view)
		}
	}

	m = pressType(m, tea.KeyEsc)

	assertSelected(t, m, exportRunB)
}
