package screens_test

// The display-name entry of the single-run digest export: pre-filling, moving
// between the two entries, submitting, cancelling and the question asked for a
// digest that also holds other runs.

import (
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/tui/screens"
)

const currentName = "release rehearsal"

// defaultPath is the path pre-filled for the export of exportRun.
const defaultPath = exportRun + ".digest.json"

func offered(current string) *screens.ExportScreen {
	s := newExport(exportRun, 120, 24)
	s.OfferDisplayName(current)
	return s
}

// entryKey sends a focus-moving or editing key that keyMsg does not know.
func entryKey(s *screens.ExportScreen, k tea.KeyType) {
	s.Update(tea.KeyMsg{Type: k})
}

func typeText(s *screens.ExportScreen, text string) {
	s.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
}

func assertName(t *testing.T, s *screens.ExportScreen, wantName string, wantChanged bool) {
	t.Helper()
	name, changed := s.DisplayName()
	if changed != wantChanged || (wantChanged && name != wantName) {
		t.Errorf("DisplayName() = %q, %v, want %q, %v", name, changed, wantName, wantChanged)
	}
}

func assertSubmitted(t *testing.T, s *screens.ExportScreen, wantPath string) {
	t.Helper()
	if s.Action() != screens.ExportSubmit || s.Path() != wantPath {
		t.Errorf("action = %v, path = %q, want submit of %q", s.Action(), s.Path(), wantPath)
	}
}

func TestExportName_PathAndPrefilledNameAreShownTogether(t *testing.T) {
	colourOff(t)

	view := stripStyling(offered(currentName).View(120, 24))

	assertContains(t, view, "Digest file path:", defaultPath, currentName)
}

func TestExportName_ThePathHasTheFocusFirst(t *testing.T) {
	s := offered(currentName)

	clearInput(s, len(defaultPath))
	typeText(s, "other.digest.json")
	press(s, "enter")

	assertSubmitted(t, s, "other.digest.json")
	assertName(t, s, "", false)
}

func TestExportName_TheFocusMovesToTheNameAndTypingChangesOnlyIt(t *testing.T) {
	for title, move := range map[string]tea.KeyType{
		"tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab, "down": tea.KeyDown, "up": tea.KeyUp,
	} {
		t.Run(title, func(t *testing.T) {
			s := offered(currentName)

			entryKey(s, move)
			typeText(s, " two")
			press(s, "enter")

			assertName(t, s, currentName+" two", true)
			assertSubmitted(t, s, defaultPath)
		})
	}
}

func TestExportName_TheFocusMovesBackToThePath(t *testing.T) {
	s := offered(currentName)

	entryKey(s, tea.KeyTab)
	entryKey(s, tea.KeyShiftTab)
	clearInput(s, len(defaultPath))
	typeText(s, "back.digest.json")
	press(s, "enter")

	assertSubmitted(t, s, "back.digest.json")
	assertName(t, s, "", false)
}

func TestExportName_ChangedMeansDifferentFromThePrefilledName(t *testing.T) {
	cases := []struct {
		title   string
		current string
		erase   int
		typed   string
		want    string
		changed bool
	}{
		{"left as it was", currentName, 0, "", "", false},
		{"typed back to the same", currentName, 1, "l", "", false},
		{"only surrounding space added", currentName, 0, "  ", "", false},
		{"replaced", currentName, len(currentName), "nightly", "nightly", true},
		{"normalised", currentName, len(currentName), "  a   b  ", "a b", true},
		{"emptied", currentName, len(currentName), "", "", true},
		{"unnamed left empty", "", 0, "", "", false},
		{"unnamed given a name", "", 0, "first", "first", true},
	}
	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			s := offered(c.current)
			entryKey(s, tea.KeyTab)
			clearInput(s, c.erase)
			if c.typed != "" {
				typeText(s, c.typed)
			}

			press(s, "enter")

			assertName(t, s, c.want, c.changed)
			assertSubmitted(t, s, defaultPath)
		})
	}
}

func TestExportName_WithoutTheEntryNoNameIsStated(t *testing.T) {
	s := newExport(exportRun, 120, 24)

	press(s, "enter")

	assertName(t, s, "", false)
}

func TestExportName_AnInvalidPathKeepsThePromptAndTakesTheFocus(t *testing.T) {
	colourOff(t)
	s := offered(currentName)
	clearInput(s, len(".json"))
	entryKey(s, tea.KeyTab)

	press(s, "enter")

	if s.Action() == screens.ExportSubmit {
		t.Fatal("an invalid path must not be submitted")
	}
	assertContains(t, stripStyling(s.View(120, 24)), "path must end in .digest.json", currentName)

	typeText(s, ".json")
	press(s, "enter")

	assertSubmitted(t, s, defaultPath)
	assertName(t, s, "", false)
}

func TestExportName_EscCancelsFromEitherEntry(t *testing.T) {
	for title, moves := range map[string]int{"path": 0, "name": 1} {
		t.Run(title, func(t *testing.T) {
			s := offered(currentName)
			for i := 0; i < moves; i++ {
				entryKey(s, tea.KeyTab)
			}

			press(s, "esc")

			if s.Action() != screens.ExportCancel {
				t.Errorf("action = %v, want cancel", s.Action())
			}
		})
	}
}

func TestExportName_TheShortHelpListsTheKeyThatSwitchesEntries(t *testing.T) {
	help := offered(currentName).Help()

	assertContains(t, help, "tab")
}

// askingUpdate is a named export submitted with a changed name and then asked to
// update a digest that keeps otherRuns other runs.
func askingUpdate(t *testing.T, otherRuns int) *screens.ExportScreen {
	t.Helper()
	s := offered(currentName)
	entryKey(s, tea.KeyTab)
	typeText(s, " two")
	press(s, "enter")
	assertSubmitted(t, s, defaultPath)
	s.Reset()
	s.AskUpdate(otherRuns)
	return s
}

func TestExportName_TheUpdateQuestionSaysTheRunIsUpdatedAndHowManyRunsStay(t *testing.T) {
	colourOff(t)

	view := stripStyling(askingUpdate(t, 37).View(160, 24))

	if !strings.Contains(strings.ToLower(view), "update") {
		t.Errorf("the question must say that the run is updated\n%s", view)
	}
	if !regexp.MustCompile(`\b37\b`).MatchString(view) {
		t.Errorf("the question must state the 37 other runs that stay\n%s", view)
	}
}

func TestExportName_TheUpdateQuestionKeepsBothEntries(t *testing.T) {
	for title, c := range map[string]struct {
		key  string
		want screens.ExportAction
	}{
		"yes": {"y", screens.ExportOverwrite},
		"no":  {"n", screens.ExportDecline},
		"esc": {"esc", screens.ExportDecline},
	} {
		t.Run(title, func(t *testing.T) {
			s := askingUpdate(t, 2)

			press(s, c.key)

			if s.Action() != c.want {
				t.Errorf("action = %v, want %v", s.Action(), c.want)
			}
			if s.Path() != defaultPath {
				t.Errorf("path = %q, want %q", s.Path(), defaultPath)
			}
			assertName(t, s, currentName+" two", true)
		})
	}
}

func TestExportName_NeverDrawsPastTheTerminal(t *testing.T) {
	colourOff(t)
	long := strings.Repeat("a very long display name ", 8)

	assertPageWithinEverySize(t, offered(long))
	assertPageWithinEverySize(t, askingUpdate(t, 12))
}
