package screens_test

// repetitions_test.go verifies the input behaviour of the RepetitionsScreen:
// the input holds only the user's value, Enter confirms it, Esc leaves the
// confirmed value alone, and Reset returns to the confirmed value. What the
// screen shows about suite defaults is in repetitions_view_test.go.

import (
	"strconv"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/tui/screens"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// newRepetitionsScreen builds a screen with no suites; override 0 or less
// means there is none.
func newRepetitionsScreen(override int) *screens.RepetitionsScreen {
	var value *int
	if override > 0 {
		value = &override
	}
	return screens.NewRepetitionsScreen(value, nil, 80, 0, plainStyles())
}

// repetitionsValue renders a confirmed value, "none" when there is none.
func repetitionsValue(v *int) string {
	if v == nil {
		return "none"
	}
	return strconv.Itoa(*v)
}

func pressKeys(s *screens.RepetitionsScreen, msgs ...tea.Msg) {
	for _, m := range msgs {
		s.Update(m)
	}
}

func digits(text string) []tea.Msg {
	var msgs []tea.Msg
	for _, r := range text {
		msgs = append(msgs, digitKey(r))
	}
	return msgs
}

func assertValue(t *testing.T, s *screens.RepetitionsScreen, want string) {
	t.Helper()
	if got := repetitionsValue(s.Value()); got != want {
		t.Errorf("Value() = %s, want %s", got, want)
	}
}

// ---------------------------------------------------------------------------
// Confirming the input
// ---------------------------------------------------------------------------

func TestRepetitionsScreen_EnterConfirmsTheInput(t *testing.T) {
	cases := []struct {
		name     string
		override int
		keys     []tea.Msg
		want     string
	}{
		{"nothing entered", 0, nil, "none"},
		{"override untouched", 3, nil, "3"},
		{"single digit", 0, digits("5"), "5"},
		{"several digits", 0, digits("100"), "100"},
		{"zero", 0, digits("0"), "none"},
		{"non-digit ignored", 0, []tea.Msg{digitKey('7'), runeKey('a')}, "7"},
		{"backspace edits the override", 42, []tea.Msg{backspaceKey()}, "4"},
		{"override cleared", 7, []tea.Msg{backspaceKey()}, "none"},
		{"typed then erased", 0, []tea.Msg{digitKey('9'), backspaceKey()}, "none"},
		{"corrected while typing", 0, []tea.Msg{digitKey('4'), digitKey('2'), backspaceKey(), digitKey('3')}, "43"},
		{"backspace on empty input", 0, []tea.Msg{backspaceKey()}, "none"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newRepetitionsScreen(c.override)
			pressKeys(s, c.keys...)

			s.Update(enterKey())

			if !s.Done() {
				t.Fatal("Done() = false after Enter, want true")
			}
			assertValue(t, s, c.want)
		})
	}
}

func TestRepetitionsScreen_TooLargeNumberIsNotConfirmed(t *testing.T) {
	const huge = "99999999999999999999"
	s := newRepetitionsScreen(3)
	pressKeys(s, digits(huge)...)

	s.Update(enterKey())

	if s.Done() {
		t.Fatal("Done() = true for a number too large for an int, want the screen to stay")
	}
	assertValue(t, s, "3")
	view := collapseWhitespace(s.View())
	if !strings.Contains(strings.ToLower(view), "too large") {
		t.Errorf("view does not say that the number is too large: %q", view)
	}
	if !strings.Contains(view, huge) {
		t.Errorf("view no longer shows the input %q: %q", huge, view)
	}
}

// ---------------------------------------------------------------------------
// Esc and Reset
// ---------------------------------------------------------------------------

func TestRepetitionsScreen_EscSetsBackAndKeepsTheValue(t *testing.T) {
	s := newRepetitionsScreen(3)
	s.Update(digitKey('9'))

	s.Update(escKey())

	if !s.Back() || s.Done() {
		t.Errorf("Back(), Done() = %v, %v after Esc, want true, false", s.Back(), s.Done())
	}
	assertValue(t, s, "3")
}

func TestRepetitionsScreen_ResetDropsTheUnconfirmedEdit(t *testing.T) {
	cases := []struct {
		name     string
		override int
		want     string
	}{
		{"no override", 0, "5"},
		{"with override", 3, "35"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newRepetitionsScreen(c.override)
			pressKeys(s, digitKey('9'), escKey())

			s.Reset()
			pressKeys(s, digitKey('5'), enterKey())

			assertValue(t, s, c.want)
		})
	}
}

func TestRepetitionsScreen_ResetKeepsTheConfirmedValueInTheInput(t *testing.T) {
	s := newRepetitionsScreen(0)
	pressKeys(s, digitKey('4'), digitKey('2'), enterKey())

	s.Reset()

	if s.Done() {
		t.Error("Done() = true after Reset, want false")
	}
	pressKeys(s, backspaceKey(), enterKey())
	assertValue(t, s, "4")
}

func TestRepetitionsScreen_ResetClearsBack(t *testing.T) {
	s := newRepetitionsScreen(0)
	s.Update(escKey())

	s.Reset()

	if s.Back() {
		t.Error("Back() = true after Reset, want false")
	}
}

func TestRepetitionsScreen_BackspaceAndResizeNeitherConfirmNorGoBack(t *testing.T) {
	s := newRepetitionsScreen(0)

	pressKeys(s, digitKey('7'), backspaceKey())
	s.Resize(120, 40)

	if s.Done() || s.Back() {
		t.Errorf("Done(), Back() = %v, %v, want false, false", s.Done(), s.Back())
	}
}
