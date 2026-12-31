package tui

// What the CSV export writes from the runs list, Across runs and the group
// comparison, and the helpers of the CSV export tests.

import (
	"context"
	"fmt"
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// tuiFakeCSVWriter records CSV writes and refuses to replace an existing path
// without overwrite.
type tuiFakeCSVWriter struct {
	existing map[string]bool
	failWith error // returned by WriteCSV when set

	writes []tuiCSVWrite
}

type tuiCSVWrite struct {
	path      string
	table     domain.CSVTable
	overwrite bool
}

func (f *tuiFakeCSVWriter) WriteCSV(_ context.Context, path string, table domain.CSVTable, overwrite bool) error {
	if f.failWith != nil {
		return f.failWith
	}
	if f.existing[path] && !overwrite {
		return fmt.Errorf("write %s: %w", path, domain.ErrCSVFileExists)
	}
	f.writes = append(f.writes, tuiCSVWrite{path: path, table: table, overwrite: overwrite})
	return nil
}

var _ domain.CSVFileWriter = (*tuiFakeCSVWriter)(nil)

// withCSVWriter gives the model's service the CSV writer, keeping the digest store.
func withCSVWriter(m Model, store *tuiFakeDigestStore, writer *tuiFakeCSVWriter) Model {
	m.opts.Service = app.New(app.Deps{
		Source:      &tuiFakeLogSource{},
		Reader:      &tuiFakeEventReader{},
		Pricing:     &tuiFakePricingStore{path: "/test/pricing.yaml"},
		Digests:     store,
		CSVFiles:    writer,
		Clock:       &tuiFakeClock{},
		Interaction: &tuiFakeInteraction{},
		ToolVersion: "test",
	})
	m.height = 40
	return m
}

// newCSVModel is the runs list over comparableStore: two dispatches in the first
// run and one in each of the other two.
func newCSVModel(t *testing.T) (Model, *tuiFakeCSVWriter) {
	t.Helper()
	store, writer := comparableStore(), &tuiFakeCSVWriter{}
	return withCSVWriter(newExportModel(t, store), store, writer), writer
}

// openCSVPrompt presses the CSV export key and requires the prompt to open.
func openCSVPrompt(t *testing.T, m Model) Model {
	t.Helper()
	m = press(m, screens.KeyExportCSV)
	requireExportScreen(t, m)
	return m
}

// exportCSV opens the prompt on the current screen and submits the suggestion.
func exportCSV(t *testing.T, m Model) Model {
	t.Helper()
	return submitPath(t, openCSVPrompt(t, m))
}

// writtenRows lists "run/group" of every row of the single write, sorted.
func writtenRows(t *testing.T, writer *tuiFakeCSVWriter) []string {
	t.Helper()
	if len(writer.writes) != 1 {
		t.Fatalf("%d CSV write(s), want 1", len(writer.writes))
	}
	table := writer.writes[0].table
	run, group := slices.Index(table.Header, "run_id"), slices.Index(table.Header, "group")
	var out []string
	for _, row := range table.Rows {
		out = append(out, row[run]+"/"+row[group])
	}
	slices.Sort(out)
	return out
}

func assertRows(t *testing.T, writer *tuiFakeCSVWriter, want ...string) {
	t.Helper()
	slices.Sort(want)
	if got := writtenRows(t, writer); !slices.Equal(got, want) {
		t.Errorf("rows (run/group) = %v, want %v", got, want)
	}
}

// allRunRows are the rows of every run of comparableStore without groups.
func allRunRows() []string {
	return []string{exportRunA + "/", exportRunA + "/", exportRunB + "/", selectionRunC + "/"}
}

func TestCSVExport_RunsList_CoversAllRunsWithoutASelection(t *testing.T) {
	m, writer := newCSVModel(t)

	exportCSV(t, m)

	assertRows(t, writer, allRunRows()...)
}

func TestCSVExport_RunsList_CoversTheSelectedRunsNotTheHighlightedOne(t *testing.T) {
	m, writer := newCSVModel(t)
	m = highlight(t, selectRuns(t, m, exportRunA, exportRunB), selectionRunC)

	exportCSV(t, m)

	assertRows(t, writer, exportRunA+"/", exportRunA+"/", exportRunB+"/")
}

func TestCSVExport_AcrossRuns_CoversTheSameRunsFromBothPages(t *testing.T) {
	for name, toPage := range map[string]func(Model) Model{
		"tables":  func(m Model) Model { return m },
		"reasons": func(m Model) Model { return press(m, screens.KeyToggleView) },
	} {
		t.Run(name+"/selection", func(t *testing.T) {
			m, writer := newCSVModel(t)
			m = press(selectRuns(t, m, exportRunB), screens.KeyAcrossRuns)

			exportCSV(t, toPage(m))

			assertRows(t, writer, exportRunB+"/")
		})
		t.Run(name+"/no selection", func(t *testing.T) {
			m, writer := newCSVModel(t)

			exportCSV(t, toPage(press(m, screens.KeyAcrossRuns)))

			assertRows(t, writer, allRunRows()...)
		})
	}
}

// chosenGroupsComparison compares two of three groups. The first holds runs A
// and B, the second run B again; the third, with run C, is left out.
func chosenGroupsComparison(t *testing.T) (Model, *tuiFakeCSVWriter) {
	t.Helper()
	m, writer := newCSVModel(t)
	m = withGroupOf(t, m, firstGroup, exportRunA, exportRunB)
	m = withGroupOf(t, m, secondGroup, exportRunB)
	m = withGroupOf(t, m, thirdGroup, selectionRunC)
	m = press(onGroups(t, m), screens.KeySelectRun)
	m = press(press(m, "j"), screens.KeySelectRun)
	m = press(m, screens.KeyCompare)
	assertOn(t, m, screens.ScreenGroupCompare)
	return m, writer
}

func TestCSVExport_GroupComparison_CoversTheComparedGroupsFromEveryPage(t *testing.T) {
	for name, toPage := range map[string]func(Model) Model{
		"overview": func(m Model) Model { return m },
		"detail":   func(m Model) Model { return pressType(m, tea.KeyEnter) },
		"reasons": func(m Model) Model {
			return press(pressType(m, tea.KeyEnter), screens.KeyToggleView)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, writer := chosenGroupsComparison(t)

			exportCSV(t, toPage(m))

			// Run B is in both groups and has its row in each.
			assertRows(t, writer,
				exportRunA+"/"+firstGroup, exportRunA+"/"+firstGroup,
				exportRunB+"/"+firstGroup, exportRunB+"/"+secondGroup)
			if got := writer.writes[0].path; got != screens.DefaultGroupsCSVName {
				t.Errorf("path = %q, want %q", got, screens.DefaultGroupsCSVName)
			}
		})
	}
}

func TestCSVExport_HasTheNamesEnteredDuringTheSession(t *testing.T) {
	store, writer := comparableStore(), &tuiFakeCSVWriter{}
	store.digest.Aggregate.Runs[1].DisplayName = oldName
	m := withCSVWriter(newExportModel(t, store), store, writer)
	m = highlight(t, m, exportRunB)
	m = press(m, screens.KeyExportRun)
	m = submitExport(t, enterName(m, len(oldName), newName))

	exportCSV(t, m)

	if len(writer.writes) != 1 {
		t.Fatalf("%d CSV write(s), want 1", len(writer.writes))
	}
	table := writer.writes[0].table
	run, name := slices.Index(table.Header, "run_id"), slices.Index(table.Header, "display_name")
	if !slices.ContainsFunc(table.Rows, func(row []string) bool { return row[run] == exportRunB }) {
		t.Fatalf("no row of the named run %s", exportRunB)
	}
	for _, row := range table.Rows {
		want := ""
		if row[run] == exportRunB {
			want = newName
		}
		if row[name] != want {
			t.Errorf("display_name of %s = %q, want %q", row[run], row[name], want)
		}
	}
}
