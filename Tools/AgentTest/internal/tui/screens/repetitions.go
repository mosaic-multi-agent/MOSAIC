package screens

import (
	"errors"
	"fmt"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
)

// RepetitionsScreen accepts the user's repetition count and lists what each
// selected suite runs without one. Only digits are accepted; an empty input or
// zero means there is no override. Enter confirms the input and sets Done; Esc
// sets Back. Up, Down, PgUp and PgDn scroll a suite list that does not fit.
type RepetitionsScreen struct {
	entry    *draftEntry
	override *int // confirmed value, nil when there is none
	defaults []SuiteRepetitions
	offset   int // first visible line of the suite list
	width    int
	height   int // 0 or less means unlimited
	styles   Styles
	done     bool
	back     bool
}

// NewRepetitionsScreen creates the screen. override is the user's current
// value, nil when there is none. height 0 or less means unlimited.
func NewRepetitionsScreen(override *int, defaults []SuiteRepetitions, width, height int, styles Styles) *RepetitionsScreen {
	s := &RepetitionsScreen{
		entry:    newDigitEntry(width),
		override: copyCount(override),
		defaults: defaults,
		width:    width,
		height:   height,
		styles:   styles,
	}
	s.showConfirmed()
	return s
}

// Update processes a key message.
func (s *RepetitionsScreen) Update(msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyMsg)
	if !ok || s.scroll(key.Type) {
		return nil
	}
	res := s.entry.update(key)
	switch {
	case res.submitted:
		s.submit(res.draft)
	case res.back:
		s.back = true
	}
	return nil
}

// submit confirms draft. A draft that is not a count stays in the input and
// leaves the confirmed value unchanged; the screen explains why.
func (s *RepetitionsScreen) submit(draft string) {
	// The submitting entry has cleared itself; put the input back.
	s.entry.field.SetValue(draft)
	value, err := parseOverride(draft)
	if err != nil {
		return
	}
	s.override = value
	s.done = true
}

// parseOverride reads an input as an override, nil when it asks for none.
func parseOverride(input string) (*int, error) {
	if input == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(input)
	switch {
	case errors.Is(err, strconv.ErrRange):
		return nil, errors.New("the number is too large")
	case err != nil:
		return nil, errors.New("this is not a number")
	case n == 0:
		return nil, nil
	}
	return &n, nil
}

// enterEffect states what Enter does with the input as it is now.
func (s *RepetitionsScreen) enterEffect() string {
	value, err := parseOverride(s.entry.draft())
	switch {
	case err != nil:
		return fmt.Sprintf("Enter: %s, nothing is confirmed", err)
	case value == nil:
		return "Enter: each suite keeps its own default"
	}
	return fmt.Sprintf("Enter: %d repetitions for all selected suites", *value)
}

// showConfirmed puts the confirmed value into the input.
func (s *RepetitionsScreen) showConfirmed() {
	text := ""
	if s.override != nil {
		text = strconv.Itoa(*s.override)
	}
	s.entry.field.SetValue(text)
}

// Done reports whether the user confirmed the repetition count.
func (s *RepetitionsScreen) Done() bool { return s.done }

// Back reports whether the user pressed Esc to navigate backward.
func (s *RepetitionsScreen) Back() bool { return s.back }

// Reset clears the Done and Back flags and puts the confirmed value back into
// the input.
func (s *RepetitionsScreen) Reset() {
	s.done = false
	s.back = false
	s.entry.reset()
	s.showConfirmed()
}

// Resize updates the available width and height without affecting Done, Back,
// or the current value.
func (s *RepetitionsScreen) Resize(width, height int) {
	s.width = width
	s.height = height
	s.entry.setWidth(width)
}

// Value returns the confirmed override, nil when there is none.
func (s *RepetitionsScreen) Value() *int { return copyCount(s.override) }

func copyCount(n *int) *int {
	if n == nil {
		return nil
	}
	v := *n
	return &v
}
