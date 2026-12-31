package tui

// Named groups of runs through the model: creating and changing them from the
// selection, and how long they last.

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/tui/screens"
)

const (
	firstGroup  = "SCL"
	secondGroup = "KPA"
)

// typeText sends text one key at a time, as a user types it.
func typeText(m Model, text string) Model {
	for _, r := range text {
		if r == ' ' {
			updated, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
			m = asModel(updated)
			continue
		}
		m = press(m, string(r))
	}
	return m
}

func eraseText(m Model, n int) Model {
	for range n {
		m = pressType(m, tea.KeyBackspace)
	}
	return m
}

// onGroups opens the groups screen from the runs list.
func onGroups(t *testing.T, m Model) Model {
	t.Helper()
	m = press(m, screens.KeyRunGroups)
	if string(m.screen) != string(screens.ScreenGroups) {
		t.Fatalf("screen = %q, want the groups screen", m.screen)
	}
	return m
}

// enterNewGroup asks for a new group on the groups screen and submits name.
func enterNewGroup(m Model, name string) Model {
	return pressType(typeText(press(m, screens.KeyNewGroup), name), tea.KeyEnter)
}

// withGroup is the runs list after a group of the selected runs was created.
func withGroup(t *testing.T, m Model, name string) Model {
	t.Helper()
	m = enterNewGroup(onGroups(t, m), name)
	assertViewHas(t, m, name)
	m = pressType(m, tea.KeyEsc)
	assertOnScreen(t, m, screenRuns)
	return m
}

func assertViewHas(t *testing.T, m Model, wants ...string) {
	t.Helper()
	view := m.View()
	for _, w := range wants {
		if !strings.Contains(view, w) {
			t.Errorf("view must show %q\n%s", w, view)
		}
	}
}

func assertViewLacks(t *testing.T, m Model, unwanted ...string) {
	t.Helper()
	view := m.View()
	for _, u := range unwanted {
		if strings.Contains(view, u) {
			t.Errorf("view must not show %q\n%s", u, view)
		}
	}
}

// groupLine is the line of the groups list that names the group.
func groupLine(t *testing.T, m Model, name string) string {
	t.Helper()
	for _, line := range strings.Split(m.View(), "\n") {
		if strings.Contains(line, name) {
			return line
		}
	}
	t.Fatalf("no line names group %q\n%s", name, m.View())
	return ""
}

// assertGroupSize checks the number of runs listed with a group.
func assertGroupSize(t *testing.T, m Model, name string, size int) {
	t.Helper()
	line := groupLine(t, m, name)
	if !strings.Contains(line, fmt.Sprint(size)) {
		t.Errorf("group %q must list %d runs: %q", name, size, line)
	}
}

// selectRuns selects the runs on the runs list, keeping earlier selections.
func selectRuns(t *testing.T, m Model, ids ...string) Model {
	t.Helper()
	for _, id := range ids {
		m = press(highlight(t, m, id), screens.KeySelectRun)
	}
	return m
}

// membersOf opens the member list of the first group from the runs list.
func membersOf(t *testing.T, m Model) Model {
	t.Helper()
	return pressType(onGroups(t, m), tea.KeyEnter)
}

func TestGroups_CreatedFromTheSelectionWithItsMembersByDisplayName(t *testing.T) {
	m := selectRuns(t, newExportModel(t, threeRunStore()), exportRunA, exportRunB)

	m = enterNewGroup(onGroups(t, m), firstGroup)

	assertOn(t, m, screens.ScreenGroups)
	assertGroupSize(t, m, firstGroup, 2)

	m = pressType(m, tea.KeyEnter)
	assertViewHas(t, m, exportRunA, oldName)
	assertViewLacks(t, m, selectionRunC, exportRunB)
}

func TestGroups_LeavingReturnsToTheRunsListWithTheSelection(t *testing.T) {
	m := selectSecondRun(t)

	m = withGroup(t, m, firstGroup)

	assertSelected(t, m, exportRunB)
	if got := m.runsScreen.SelectedRunID(); got != exportRunB {
		t.Errorf("highlighted run = %q, want %q", got, exportRunB)
	}
}

func TestGroups_TheNameEntryTakesEveryKey(t *testing.T) {
	// Every letter here is a key on some screen.
	const name = "qsp ndrac?eg"
	m := selectSecondRun(t)

	m = enterNewGroup(onGroups(t, m), name)

	assertOn(t, m, screens.ScreenGroups)
	assertGroupSize(t, m, name, 1)
}

func TestGroups_AbandoningTheNameEntryCreatesNothing(t *testing.T) {
	m := onGroups(t, selectSecondRun(t))

	m = typeText(press(m, screens.KeyNewGroup), "abandoned")
	m = pressType(m, tea.KeyEsc)

	assertOn(t, m, screens.ScreenGroups)
	assertViewLacks(t, m, "abandoned")
}

func TestGroups_NothingSelectedIsSaidWithoutAskingForAName(t *testing.T) {
	m := onGroups(t, newExportModel(t, threeRunStore()))

	m = press(m, screens.KeyNewGroup)
	assertViewHas(t, m, screens.ErrNoRunsSelected.Error())

	m = pressType(typeText(m, "unwanted"), tea.KeyEnter)
	assertViewLacks(t, m, "unwanted")
}

func TestGroups_ABlankNameIsRefusedAndTheEntryStaysOpen(t *testing.T) {
	m := onGroups(t, selectSecondRun(t))

	m = enterNewGroup(m, "   ")
	assertViewHas(t, m, screens.ErrGroupNameBlank.Error())

	m = pressType(typeText(m, firstGroup), tea.KeyEnter)
	assertGroupSize(t, m, firstGroup, 1)
	assertViewLacks(t, m, screens.ErrGroupNameBlank.Error())
}

func TestGroups_AUsedNameIsRefusedAndTheEntryStaysOpen(t *testing.T) {
	m := withGroup(t, selectSecondRun(t), firstGroup)
	m = onGroups(t, m)

	m = enterNewGroup(m, firstGroup)
	assertViewHas(t, m, screens.ErrGroupNameUsed.Error())

	// The entry keeps its text, so one more character makes another name.
	m = pressType(typeText(m, "2"), tea.KeyEnter)
	assertViewHas(t, m, firstGroup+"2")
	assertViewLacks(t, m, screens.ErrGroupNameUsed.Error())
}

func TestGroups_TheSelectedRunsAreAddedToTheHighlightedGroup(t *testing.T) {
	m := withGroup(t, selectSecondRun(t), firstGroup)
	// Two new runs, so adding only the highlighted one is not enough.
	m = selectRuns(t, press(m, screens.KeyClearSelection), exportRunA, selectionRunC)

	m = press(onGroups(t, m), screens.KeyAddToGroup)

	assertGroupSize(t, m, firstGroup, 3)
	m = pressType(m, tea.KeyEnter)
	assertViewHas(t, m, exportRunA, oldName, selectionRunC)
}

func TestGroups_AddingWithNothingSelectedIsSaid(t *testing.T) {
	m := withGroup(t, selectSecondRun(t), firstGroup)
	m = press(m, screens.KeyClearSelection)

	m = press(onGroups(t, m), screens.KeyAddToGroup)

	assertViewHas(t, m, screens.ErrNoRunsSelected.Error())
	assertGroupSize(t, m, firstGroup, 1)
}

func TestGroups_AMemberIsRemovedAndAnEmptiedGroupStays(t *testing.T) {
	m := selectRuns(t, newExportModel(t, threeRunStore()), selectionRunC)
	m = withGroup(t, m, firstGroup)

	m = press(membersOf(t, m), screens.KeyDelete)

	assertViewLacks(t, m, selectionRunC)
	m = pressType(m, tea.KeyEsc)
	assertOn(t, m, screens.ScreenGroups)
	assertGroupSize(t, m, firstGroup, 0)
}

func TestGroups_AGroupIsRenamed(t *testing.T) {
	m := withGroup(t, selectSecondRun(t), firstGroup)
	m = onGroups(t, m)

	m = eraseText(press(m, screens.KeyRenameGroup), len(firstGroup))
	m = pressType(typeText(m, secondGroup), tea.KeyEnter)

	assertGroupSize(t, m, secondGroup, 1)
	assertViewLacks(t, m, firstGroup)
}

func TestGroups_ARefusedRenameIsSaidAndTheEntryStaysOpen(t *testing.T) {
	const renamed = secondGroup + "2"
	m := withGroup(t, selectSecondRun(t), firstGroup)
	m = withGroup(t, m, secondGroup)
	m = onGroups(t, m)

	m = eraseText(press(m, screens.KeyRenameGroup), len(firstGroup))
	m = pressType(typeText(m, secondGroup), tea.KeyEnter)
	assertViewHas(t, m, screens.ErrGroupNameUsed.Error())

	// The entry keeps its text, so one more character completes the rename.
	m = pressType(typeText(m, "2"), tea.KeyEnter)
	assertViewHas(t, m, renamed)
	assertViewLacks(t, m, firstGroup, screens.ErrGroupNameUsed.Error())

	m = eraseText(press(m, screens.KeyRenameGroup), len(renamed))
	m = pressType(m, tea.KeyEnter)
	assertViewHas(t, m, screens.ErrGroupNameBlank.Error())

	m = pressType(typeText(m, firstGroup), tea.KeyEnter)
	assertGroupSize(t, m, firstGroup, 1)
	assertViewLacks(t, m, renamed, screens.ErrGroupNameBlank.Error())
}

func TestGroups_AGroupIsDeletedOnlyAfterConfirmation(t *testing.T) {
	m := withGroup(t, selectSecondRun(t), firstGroup)
	m = onGroups(t, m)

	kept := press(press(m, screens.KeyDelete), "n")
	assertViewHas(t, kept, firstGroup)
	// The question is closed, so esc leaves the screen.
	kept = pressType(kept, tea.KeyEsc)
	assertOnScreen(t, kept, screenRuns)

	m = press(press(onGroups(t, kept), screens.KeyDelete), "y")
	m = pressType(m, tea.KeyEsc)
	assertOnScreen(t, m, screenRuns)
	assertViewLacks(t, onGroups(t, m), firstGroup)
}

func TestGroups_ARunCanBeInSeveralGroups(t *testing.T) {
	m := withGroup(t, selectSecondRun(t), firstGroup)
	m = withGroup(t, m, secondGroup)

	m = onGroups(t, m)

	assertGroupSize(t, m, firstGroup, 1)
	assertGroupSize(t, m, secondGroup, 1)
	m = pressType(m, tea.KeyEnter)
	assertViewHas(t, m, oldName)
	m = pressType(press(pressType(m, tea.KeyEsc), "j"), tea.KeyEnter)
	assertViewHas(t, m, oldName)
}

func TestGroups_TheOpenHelpOverlayOfTheRunsListTakesTheGroupsKey(t *testing.T) {
	m := press(newExportModel(t, threeRunStore()), screens.KeyHelp)

	m = press(m, screens.KeyRunGroups)

	assertOnScreen(t, m, screenRuns)
	m = press(m, screens.KeyHelp)
	onGroups(t, m)
}

// ---------------------------------------------------------------------------
// How long groups last
// ---------------------------------------------------------------------------

// groupedModel is the runs list with one group holding the second run.
func groupedModel(t *testing.T) Model {
	t.Helper()
	return withGroup(t, selectSecondRun(t), firstGroup)
}

func assertGroupKept(t *testing.T, m Model, member string) {
	t.Helper()
	m = onGroups(t, m)
	assertGroupSize(t, m, firstGroup, 1)
	assertViewHas(t, pressType(m, tea.KeyEnter), member)
}

func TestGroups_AreKeptAfterARepricing(t *testing.T) {
	m := groupedModel(t)

	updated, _ := m.Update(pricingEditDoneMsg{result: app.PricingEditResult{Outcome: app.PricingEditSaved, Report: m.report}})
	m = asModel(updated)

	assertGroupKept(t, m, oldName)
}

func TestGroups_AreKeptAfterOpeningARunAndTheAcrossRunsView(t *testing.T) {
	m := pressType(pressType(groupedModel(t), tea.KeyEnter), tea.KeyEsc)
	m = pressType(press(m, screens.KeyAcrossRuns), tea.KeyEsc)

	assertGroupKept(t, m, oldName)
}

func TestGroups_AreKeptAfterAnExport(t *testing.T) {
	cases := map[string]func(t *testing.T, m Model) Model{
		"written": func(t *testing.T, m Model) Model { return submitExport(t, press(m, "e")) },
		"all runs written": func(t *testing.T, m Model) Model {
			return submitExport(t, press(m, "E"))
		},
		"cancelled": func(t *testing.T, m Model) Model { return pressType(press(m, "e"), tea.KeyEsc) },
	}
	for name, export := range cases {
		t.Run(name, func(t *testing.T) {
			m := export(t, groupedModel(t))

			assertOnScreen(t, m, screenRuns)
			assertGroupKept(t, m, oldName)
		})
	}
}

func TestGroups_AreKeptAfterANameChangeAndShowTheNewName(t *testing.T) {
	m := renameSecondRun(t, groupedModel(t), newName)

	assertGroupKept(t, m, newName)
}

func TestGroups_AreKeptWhenTheSourcePromptIsLeftWithoutLoading(t *testing.T) {
	m := pressType(press(groupedModel(t), "s"), tea.KeyEsc)

	assertOnScreen(t, m, screenRuns)
	assertGroupKept(t, m, oldName)
}

func TestGroups_AreAllRemovedWithTheSelectionByLoadingASource(t *testing.T) {
	m := withGroup(t, groupedModel(t), secondGroup)

	m = reload(t, m)

	assertOnScreen(t, m, screenRuns)
	assertSelected(t, m)
	m = onGroups(t, m)
	assertViewLacks(t, m, firstGroup, secondGroup)

	// The names are free again.
	m = pressType(m, tea.KeyEsc)
	m = withGroup(t, selectRuns(t, m, exportRunA), firstGroup)
	assertGroupSize(t, onGroups(t, m), firstGroup, 1)
}

func TestGroups_NothingAboutGroupsIsWrittenToDisk(t *testing.T) {
	const marker = "unwritten-group-marker"
	store := threeRunStore()
	m := selectRuns(t, newExportModel(t, store), exportRunA)
	m = withGroup(t, m, marker)

	m = submitExport(t, press(m, "E"))

	assertOnScreen(t, m, screenRuns)
	if len(store.writes) == 0 {
		t.Fatal("setup: nothing was written")
	}
	for _, w := range store.writes {
		if strings.Contains(fmt.Sprintf("%#v", w.d), marker) {
			t.Errorf("the written digest holds group data: %+v", w.d)
		}
	}
}
