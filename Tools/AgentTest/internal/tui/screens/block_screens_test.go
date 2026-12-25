package screens_test

// The three block setting screens: the shown default, confirming it, editing,
// and refusing values the command line would refuse.

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"mosaic-agent-test/internal/tui/screens"
)

// refusal matches the explanation of a refused value.
var refusal = regexp.MustCompile(`(?i)at least|must|greater|above|more than|invalid|positive`)

// settingScreen is what the three screens have in common.
type settingScreen interface {
	Update(msg tea.Msg) tea.Cmd
	View() string
	Done() bool
	Back() bool
	Reset()
	WasEdited() bool
	Resize(width int)
}

type blockScreenCase struct {
	name string
	// open returns the screen showing its default, and its value as text.
	open  func() (settingScreen, func() string)
	shown string // the default as it appears on the screen
	def   string // the default as returned by Value
	typed string
	want  string // Value after confirming typed
	bad   []string
}

func countCase(name string, open func() (settingScreen, func() string), def string) blockScreenCase {
	return blockScreenCase{name: name, open: open, shown: def, def: def, typed: "23", want: "23", bad: []string{"0", "00"}}
}

func blockScreenCases() []blockScreenCase {
	return []blockScreenCase{
		countCase("failed launches", func() (settingScreen, func() string) {
			s := screens.NewBlockAfterScreen(5, 80, plainStyles())
			return s, func() string { return fmt.Sprint(s.Value()) }
		}, "5"),
		countCase("tries", func() (settingScreen, func() string) {
			s := screens.NewBlockTriesScreen(15, 80, plainStyles())
			return s, func() string { return fmt.Sprint(s.Value()) }
		}, "15"),
		{
			name: "longest wait",
			open: func() (settingScreen, func() string) {
				s := screens.NewBlockMaxWaitScreen(30*time.Minute, 80, plainStyles())
				return s, func() string { return s.Value().String() }
			},
			shown: "30m", def: "30m0s", typed: "1h30m", want: "1h30m0s",
			bad: []string{"0s", "0", "5", "soon", "-1m"},
		},
	}
}

func typeValue(s settingScreen, text string) {
	for _, r := range text {
		s.Update(runeKey(r))
	}
}

func forEachBlockScreen(t *testing.T, run func(t *testing.T, c blockScreenCase, s settingScreen, value func() string)) {
	for _, c := range blockScreenCases() {
		t.Run(c.name, func(t *testing.T) {
			s, value := c.open()
			run(t, c, s, value)
		})
	}
}

func TestBlockScreens_EnterConfirmsTheShownDefault(t *testing.T) {
	forEachBlockScreen(t, func(t *testing.T, c blockScreenCase, s settingScreen, value func() string) {
		if !strings.Contains(s.View(), c.shown) {
			t.Errorf("view does not show the default %q:\n%s", c.shown, s.View())
		}

		s.Update(enterKey())

		if !s.Done() || s.Back() || s.WasEdited() {
			t.Errorf("Done, Back, WasEdited = %v, %v, %v; want true, false, false", s.Done(), s.Back(), s.WasEdited())
		}
		if value() != c.def {
			t.Errorf("Value() = %s, want the default %s", value(), c.def)
		}
	})
}

func TestBlockScreens_ATypedValueIsConfirmed(t *testing.T) {
	forEachBlockScreen(t, func(t *testing.T, c blockScreenCase, s settingScreen, value func() string) {
		typeValue(s, c.typed+"9")
		s.Update(backspaceKey())
		if !strings.Contains(s.View(), c.typed) {
			t.Errorf("view does not show the draft %q:\n%s", c.typed, s.View())
		}

		s.Update(enterKey())

		if !s.Done() || !s.WasEdited() {
			t.Errorf("Done, WasEdited = %v, %v; want true, true", s.Done(), s.WasEdited())
		}
		if value() != c.want {
			t.Errorf("Value() = %s, want %s", value(), c.want)
		}
	})
}

func TestBlockScreens_AnInvalidValueIsExplainedAndNotAccepted(t *testing.T) {
	for _, c := range blockScreenCases() {
		for _, bad := range c.bad {
			t.Run(c.name+" "+bad, func(t *testing.T) {
				s, value := c.open()
				if refusal.MatchString(s.View()) {
					t.Fatalf("an explanation is shown before any input:\n%s", s.View())
				}

				typeValue(s, bad)
				s.Update(enterKey())

				if s.Done() || s.Back() {
					t.Errorf("Done, Back = %v, %v after %q; want the screen to stay", s.Done(), s.Back(), bad)
				}
				if value() != c.def {
					t.Errorf("Value() = %s after %q, want %s unchanged", value(), bad, c.def)
				}
				if !refusal.MatchString(collapseWhitespace(s.View())) {
					t.Errorf("%q is not explained:\n%s", bad, s.View())
				}
			})
		}
	}
}

func TestBlockScreens_AValidValueCanFollowAnInvalidOne(t *testing.T) {
	forEachBlockScreen(t, func(t *testing.T, c blockScreenCase, s settingScreen, value func() string) {
		typeValue(s, c.bad[0])
		s.Update(enterKey())
		for range len(c.bad[0]) {
			s.Update(backspaceKey())
		}

		typeValue(s, c.typed)
		s.Update(enterKey())

		if !s.Done() || value() != c.want {
			t.Errorf("Done, Value = %v, %s; want true, %s", s.Done(), value(), c.want)
		}
	})
}

func TestBlockScreens_EscGoesBackAndKeepsTheValue(t *testing.T) {
	forEachBlockScreen(t, func(t *testing.T, c blockScreenCase, s settingScreen, value func() string) {
		typeValue(s, c.typed)

		s.Update(escKey())

		if !s.Back() || s.Done() || value() != c.def {
			t.Errorf("Back, Done, Value = %v, %v, %s; want true, false, %s", s.Back(), s.Done(), value(), c.def)
		}

		s.Reset()

		if s.Back() || s.Done() || s.WasEdited() {
			t.Errorf("Back, Done, WasEdited = %v, %v, %v after Reset; want all false", s.Back(), s.Done(), s.WasEdited())
		}
		if !strings.Contains(s.View(), c.shown) {
			t.Errorf("view does not show %q after Reset:\n%s", c.shown, s.View())
		}
	})
}

func TestBlockScreens_FitANarrowedWindow(t *testing.T) {
	forEachBlockScreen(t, func(t *testing.T, c blockScreenCase, s settingScreen, _ func() string) {
		s.Resize(30)

		for _, line := range strings.Split(s.View(), "\n") {
			if lipgloss.Width(line) > 30 {
				t.Errorf("line is wider than 30: %q", line)
			}
		}
		if s.Done() || s.Back() {
			t.Error("resizing set Done or Back")
		}
	})
}
