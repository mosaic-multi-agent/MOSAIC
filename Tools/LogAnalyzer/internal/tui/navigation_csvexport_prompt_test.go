package tui

// The CSV export prompt through the model: suggestion, invalid path, existing
// file, cancel, failure, the way back to the origin screen, open overlays and the
// other exports.

import (
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/tui/screens"
)

// csvOrigin is a screen the CSV export starts from, with the file name it suggests.
type csvOrigin struct {
	name      string
	suggested string
	open      func(t *testing.T) (Model, *tuiFakeCSVWriter)
}

// csvOrigins are the runs list with a selection, both Across runs pages (sorted
// by name on the tables) and the three group comparison pages.
func csvOrigins() []csvOrigin {
	across := func(keys ...string) func(t *testing.T) (Model, *tuiFakeCSVWriter) {
		return func(t *testing.T) (Model, *tuiFakeCSVWriter) {
			m, writer := newCSVModel(t)
			m = press(selectRuns(t, m, exportRunB), screens.KeyAcrossRuns)
			for _, k := range keys {
				m = press(m, k)
			}
			return m, writer
		}
	}
	compare := func(steps ...func(Model) Model) func(t *testing.T) (Model, *tuiFakeCSVWriter) {
		return func(t *testing.T) (Model, *tuiFakeCSVWriter) {
			m, writer := chosenGroupsComparison(t)
			for _, step := range steps {
				m = step(m)
			}
			return m, writer
		}
	}
	detail := func(m Model) Model { return pressType(m, tea.KeyEnter) }
	reasons := func(m Model) Model { return press(m, screens.KeyToggleView) }
	runs := func(t *testing.T) (Model, *tuiFakeCSVWriter) {
		m, writer := newCSVModel(t)
		return highlight(t, selectRuns(t, m, exportRunA), exportRunB), writer
	}
	return []csvOrigin{
		{"runs list", screens.DefaultRunsCSVName, runs},
		{"across runs tables", screens.DefaultRunsCSVName, across(screens.KeySort)},
		{"across runs reasons", screens.DefaultRunsCSVName, across(screens.KeyToggleView)},
		{"comparison overview", screens.DefaultGroupsCSVName, compare()},
		{"comparison detail", screens.DefaultGroupsCSVName, compare(detail)},
		{"comparison reasons", screens.DefaultGroupsCSVName, compare(detail, reasons)},
	}
}

// originView is the screen as it is drawn above the one-line status. Take it
// before the export, because the models share their screens.
func originView(m Model) string {
	m.height--
	return m.View()
}

// assertBackOn checks the screen, everything drawn above the status line and the
// runs list's cursor and selection against the state before the export. shown is
// originView of the model before the export.
func assertBackOn(t *testing.T, before Model, shown string, after Model) {
	t.Helper()
	if after.screen != before.screen {
		t.Fatalf("screen = %q, want %q", after.screen, before.screen)
	}
	view := after.View()
	if got := view[:max(strings.LastIndex(view, "\n"), 0)]; got != shown {
		t.Errorf("view above the status = \n%s\nwant the unchanged\n%s", got, shown)
	}
	if before.screen == screenRuns {
		if got, want := after.runsScreen.SelectedRunID(), before.runsScreen.SelectedRunID(); got != want {
			t.Errorf("highlighted run = %q, want %q", got, want)
		}
		assertSelected(t, after, before.runsScreen.SelectionIDs()...)
	}
}

// outcomeLine is the last line of the view that contains text.
func outcomeLine(t *testing.T, m Model, text string) string {
	t.Helper()
	lines := strings.Split(m.View(), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Contains(lines[i], text) {
			return lines[i]
		}
	}
	t.Fatalf("no line shows %q\n%s", text, m.View())
	return ""
}

func forEachOrigin(t *testing.T, test func(t *testing.T, o csvOrigin)) {
	t.Helper()
	for _, o := range csvOrigins() {
		t.Run(o.name, func(t *testing.T) { test(t, o) })
	}
}

func TestCSVExport_PromptSuggestsAFileName(t *testing.T) {
	forEachOrigin(t, func(t *testing.T, o csvOrigin) {
		m, writer := o.open(t)

		m = openCSVPrompt(t, m)

		assertViewHas(t, m, "CSV", o.suggested)
		if len(writer.writes) != 0 {
			t.Errorf("%d write(s) while opening the prompt", len(writer.writes))
		}
	})
}

// assertStatesCoverage checks that the open prompt of the origin states what will
// be exported: the compared groups, or the one selected run of three.
func assertStatesCoverage(t *testing.T, o csvOrigin, m Model) {
	t.Helper()
	if o.suggested == screens.DefaultGroupsCSVName {
		assertViewHas(t, m, firstGroup, secondGroup)
		if strings.Contains(m.View(), thirdGroup) {
			t.Errorf("prompt names the group %q that is not compared\n%s", thirdGroup, m.View())
		}
		return
	}
	if !regexp.MustCompile(`\b1\b[^\n]*\bof\b[^\n]*\b3\b`).MatchString(m.View()) {
		t.Errorf("prompt must state 1 selected run of 3\n%s", m.View())
	}
}

func TestCSVExport_PromptStatesTheSelectionOrTheComparedGroups(t *testing.T) {
	forEachOrigin(t, func(t *testing.T, o csvOrigin) {
		m, _ := o.open(t)

		m = openCSVPrompt(t, m)

		assertStatesCoverage(t, o, m)
	})
}

func TestCSVExport_PromptStatesAllRunsWithoutASelection(t *testing.T) {
	for name, toOrigin := range map[string]func(Model) Model{
		"runs list":          func(m Model) Model { return m },
		"across runs tables": func(m Model) Model { return press(m, screens.KeyAcrossRuns) },
		"across runs reasons": func(m Model) Model {
			return press(press(m, screens.KeyAcrossRuns), screens.KeyToggleView)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newCSVModel(t)

			m = openCSVPrompt(t, toOrigin(m))

			if !regexp.MustCompile(`(?i)\ball\b[^\n]*\bruns\b`).MatchString(m.View()) {
				t.Errorf("prompt must state that all runs are exported\n%s", m.View())
			}
		})
	}
}

func TestCSVExport_WrittenReturnsToTheOriginWithTheOutcome(t *testing.T) {
	forEachOrigin(t, func(t *testing.T, o csvOrigin) {
		before, writer := o.open(t)
		shown := originView(before)

		m := exportCSV(t, before)

		assertBackOn(t, before, shown, m)
		if len(writer.writes) != 1 || writer.writes[0].path != o.suggested || writer.writes[0].overwrite {
			t.Fatalf("writes = %+v, want one of %s without overwrite", writer.writes, o.suggested)
		}
		outcomeLine(t, m, o.suggested)
	})
}

func TestCSVExport_OutcomeStatesRowsRunsAndPath(t *testing.T) {
	m, _ := newCSVModel(t)

	m = exportCSV(t, m)

	line := outcomeLine(t, m, screens.DefaultRunsCSVName)
	for _, count := range []string{`\b4\b`, `\b3\b`} {
		if !regexp.MustCompile(count).MatchString(line) {
			t.Errorf("status must state 4 rows and 3 runs: %q", line)
		}
	}
}

func TestCSVExport_CancelReturnsToTheOriginAndWritesNothing(t *testing.T) {
	forEachOrigin(t, func(t *testing.T, o csvOrigin) {
		before, writer := o.open(t)
		shown := originView(before)

		m := pressType(openCSVPrompt(t, before), tea.KeyEsc)

		assertBackOn(t, before, shown, m)
		assertViewHas(t, m, "Export cancelled")
		if len(writer.writes) != 0 {
			t.Errorf("%d write(s) after cancelling", len(writer.writes))
		}
	})
}

func TestCSVExport_AnExistingFileIsReplacedAfterConfirmation(t *testing.T) {
	forEachOrigin(t, func(t *testing.T, o csvOrigin) {
		before, writer := o.open(t)
		writer.existing = map[string]bool{o.suggested: true}
		shown := originView(before)

		m := exportCSV(t, before)

		requireExportScreen(t, m)
		assertViewHas(t, m, o.suggested, "Overwrite")
		if len(writer.writes) != 0 {
			t.Fatalf("%d write(s) before the confirmation", len(writer.writes))
		}

		m = confirmOverwrite(t, m)

		assertBackOn(t, before, shown, m)
		if len(writer.writes) != 1 || !writer.writes[0].overwrite {
			t.Fatalf("writes = %+v, want one with overwrite", writer.writes)
		}
		outcomeLine(t, m, o.suggested)
	})
}

func TestCSVExport_DecliningTheReplacementWritesNothing(t *testing.T) {
	forEachOrigin(t, func(t *testing.T, o csvOrigin) {
		before, writer := o.open(t)
		writer.existing = map[string]bool{o.suggested: true}
		shown := originView(before)

		m := press(exportCSV(t, before), "n")

		assertBackOn(t, before, shown, m)
		assertViewHas(t, m, "Export cancelled")
		if len(writer.writes) != 0 {
			t.Errorf("%d write(s) after declining", len(writer.writes))
		}
	})
}

func TestCSVExport_AFailedWriteIsReportedOnTheOrigin(t *testing.T) {
	forEachOrigin(t, func(t *testing.T, o csvOrigin) {
		before, writer := o.open(t)
		writer.failWith = errDiskFull
		shown := originView(before)

		m := exportCSV(t, before)

		assertBackOn(t, before, shown, m)
		assertViewHas(t, m, "Export failed", "disk full")
	})
}

func TestCSVExport_AnInvalidPathKeepsThePromptOpen(t *testing.T) {
	m, writer := newCSVModel(t)
	m = openCSVPrompt(t, m)
	m = typeText(eraseText(m, len(screens.DefaultRunsCSVName)), "runs.txt")

	m = pressType(m, tea.KeyEnter)

	requireExportScreen(t, m)
	assertViewHas(t, m, "runs.txt", ".csv")
	if len(writer.writes) != 0 {
		t.Errorf("%d write(s) of an invalid path", len(writer.writes))
	}
}

func TestCSVExport_AnOpenOverlayTakesTheExportKey(t *testing.T) {
	runsList := csvOrigins()[0]
	tables := csvOrigins()[1]
	comparison := csvOrigins()[3]
	cases := map[string]struct {
		origin  csvOrigin
		overlay string
		close   tea.KeyType
	}{
		"runs help":       {runsList, screens.KeyHelp, tea.KeyEsc},
		"runs findings":   {runsList, screens.KeyFindings, tea.KeyEsc},
		"across help":     {tables, screens.KeyHelp, tea.KeyEsc},
		"comparison help": {comparison, screens.KeyHelp, tea.KeyEsc},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m, _ := c.origin.open(t)
			shown := m.screen
			m = press(m, c.overlay)

			m = press(m, screens.KeyExportCSV)

			assertOnScreen(t, m, shown)
			openCSVPrompt(t, pressType(m, c.close))
		})
	}
}

func TestCSVExport_IsNotOfferedOnPerRunViewsOrTheGroupsScreen(t *testing.T) {
	for name, open := range map[string]func(t *testing.T, m Model) Model{
		"dispatches": func(_ *testing.T, m Model) Model { return pressType(m, tea.KeyEnter) },
		"groups":     onGroups,
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := newCSVModel(t)
			m = open(t, m)
			shown := m.screen

			m = press(m, screens.KeyExportCSV)

			assertOnScreen(t, m, shown)
		})
	}
}

func TestCSVExport_DigestExportStaysUnavailableOnAcrossRunsAndTheComparison(t *testing.T) {
	for _, o := range csvOrigins()[1:] { // all but the runs list
		for _, key := range []string{screens.KeyExportRun, screens.KeyExportAll} {
			t.Run(o.name+"/"+key, func(t *testing.T) {
				m, _ := o.open(t)
				shown := m.screen

				m = press(m, key)

				assertOnScreen(t, m, shown)
			})
		}
	}
}

func TestCSVExport_TheDigestExportStillWorksAfterACSVExport(t *testing.T) {
	store, writer := comparableStore(), &tuiFakeCSVWriter{}
	m := withCSVWriter(newExportModel(t, store), store, writer)
	m = pressType(openCSVPrompt(t, m), tea.KeyEsc)

	m = press(m, screens.KeyExportAll)
	requireExportScreen(t, m)
	assertViewHas(t, m, "Export all runs", screens.DefaultAllRunsDigestName)
	m = submitExport(t, m)

	if len(store.writes) != 1 || len(writer.writes) != 0 {
		t.Errorf("%d digest and %d CSV write(s), want 1 and 0", len(store.writes), len(writer.writes))
	}
	assertOnScreen(t, m, screenRuns)
}

func TestCSVExport_TheDigestExportStillWorksAfterACompletedCSVExport(t *testing.T) {
	for name, failWith := range map[string]error{"written": nil, "failed": errDiskFull} {
		t.Run(name, func(t *testing.T) {
			store, writer := comparableStore(), &tuiFakeCSVWriter{failWith: failWith}
			m := withCSVWriter(newExportModel(t, store), store, writer)
			m = exportCSV(t, m)

			m = press(m, screens.KeyExportAll)
			requireExportScreen(t, m)
			assertViewHas(t, m, "Export all runs", screens.DefaultAllRunsDigestName)
			m = submitExport(t, m)

			if len(store.writes) != 1 {
				t.Errorf("%d digest write(s), want 1", len(store.writes))
			}
			assertOnScreen(t, m, screenRuns)
		})
	}
}
