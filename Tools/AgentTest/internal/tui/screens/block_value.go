package screens

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// valueScreen is the common part of the block setting screens: one typed value
// that is checked on Enter. A refused value is explained and leaves the screen
// open with the confirmed value unchanged.
type valueScreen[T any] struct {
	value   T // last confirmed value (or initial)
	entry   *draftEntry
	width   int
	styles  Styles
	done    bool
	back    bool
	refusal string // why the last submitted value was not accepted

	title  string
	help   string
	parse  func(draft string) (value T, refusal string)
	format func(T) string
}

// Update processes a key message. Enter confirms the draft, or the shown value
// when nothing was typed; Esc sets Back.
func (s *valueScreen[T]) Update(msg tea.Msg) tea.Cmd {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return nil
	}
	res := s.entry.update(key)
	switch {
	case res.submitted:
		s.submit(res.draft)
	case res.back:
		s.back = true
		s.refusal = ""
	case s.entry.draft() != "":
		s.refusal = ""
	}
	return nil
}

func (s *valueScreen[T]) submit(draft string) {
	s.refusal = ""
	if draft != "" {
		value, refusal := s.parse(draft)
		if refusal != "" {
			s.refusal = "invalid value " + strconv.Quote(draft) + ": " + refusal
			return
		}
		s.value = value
	}
	s.done = true
}

// View renders the screen with theme-resolved styles.
func (s *valueScreen[T]) View() string {
	title := s.styles.Title.Render(s.title)
	value := s.entry.render(s.format(s.value), s.styles.Selected)
	content := title + "\n\n  " + value + "\n\n"
	if s.refusal != "" {
		content += s.styles.Body.Render(s.refusal) + "\n\n"
	}
	content += s.styles.Help.Render(s.help)
	if s.width > 0 {
		return lipgloss.NewStyle().Width(s.width).Render(content)
	}
	return content
}

// Done reports whether the user confirmed the value.
func (s *valueScreen[T]) Done() bool { return s.done }

// Back reports whether the user pressed Esc to navigate backward.
func (s *valueScreen[T]) Back() bool { return s.back }

// Reset clears the Done and Back flags, the draft, the edited flag and any
// explanation; the confirmed value is kept.
func (s *valueScreen[T]) Reset() {
	s.done = false
	s.back = false
	s.refusal = ""
	s.entry.reset()
}

// WasEdited reports whether the user typed or deleted anything since the screen
// was created or last Reset.
func (s *valueScreen[T]) WasEdited() bool { return s.entry.edited }

// Resize updates the available width.
func (s *valueScreen[T]) Resize(width int) {
	s.width = width
	s.entry.setWidth(width)
}

// Value returns the currently confirmed value.
func (s *valueScreen[T]) Value() T { return s.value }

// newCountScreen builds a screen for a whole number from 1.
func newCountScreen(title string, initial int, width int, styles Styles) valueScreen[int] {
	return valueScreen[int]{
		value:  initial,
		entry:  newDigitEntry(width),
		width:  width,
		styles: styles,
		title:  title,
		help:   "type digits  backspace delete  enter confirm  esc back",
		parse:  parseCount,
		format: strconv.Itoa,
	}
}

func parseCount(draft string) (int, string) {
	n, err := strconv.Atoi(draft)
	if err != nil || n < 1 {
		return 0, "must be a whole number of at least 1"
	}
	return n, ""
}
