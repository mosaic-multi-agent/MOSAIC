package screens

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	listIndent       = "  "
	repetitionsHelp  = "type digits  backspace delete  enter confirm  esc back"
	repetitionsMoves = "  up/down pgup/pgdn scroll"
)

// repetitionsLayout is the screen as lines: what stays in place above and below
// the suite list, and the list with the window of it that is shown.
type repetitionsLayout struct {
	head    []string
	list    []string
	owners  []int // the suite each list line belongs to
	foot    []string
	room    int // list lines shown at once
	scrolls bool
}

// maxOffset is the last offset that still fills the window.
func (l repetitionsLayout) maxOffset() int { return max(len(l.list)-l.room, 0) }

// View renders the repetitions screen with theme-resolved styles.
func (s *RepetitionsScreen) View() string {
	l := s.layout()
	lines := append([]string{}, l.head...)
	if !l.scrolls {
		lines = append(lines, l.list...)
	} else {
		lines = append(lines, s.window(l)...)
	}
	return strings.Join(append(lines, l.foot...), "\n")
}

// window returns the visible part of the list between the lines that say how
// many suites are hidden on either side.
func (s *RepetitionsScreen) window(l repetitionsLayout) []string {
	from := min(s.offset, l.maxOffset())
	to := min(from+l.room, len(l.list))

	var lines []string
	if from > 0 {
		lines = append(lines, s.wrap(hiddenNote(l.owners[from-1]+1, "above"), s.styles.Muted)...)
	}
	lines = append(lines, l.list[from:to]...)
	if to < len(l.list) {
		below := len(s.defaults) - l.owners[to]
		lines = append(lines, s.wrap(hiddenNote(below, "below"), s.styles.Muted)...)
	}
	return lines
}

func hiddenNote(count int, side string) string {
	noun := "suites"
	if count == 1 {
		noun = "suite"
	}
	return fmt.Sprintf("%s%d %s hidden %s", listIndent, count, noun, side)
}

// scroll moves the list for a scroll key and reports whether key was one.
func (s *RepetitionsScreen) scroll(key tea.KeyType) bool {
	l := s.layout()
	var delta int
	switch key {
	case tea.KeyUp:
		delta = -1
	case tea.KeyDown:
		delta = 1
	case tea.KeyPgUp:
		delta = -l.room
	case tea.KeyPgDown:
		delta = l.room
	default:
		return false
	}
	s.offset = max(min(min(s.offset, l.maxOffset())+delta, l.maxOffset()), 0)
	return true
}

// layout arranges the screen for the current size. On a terminal too low for
// everything the list scrolls; if there is still no room for one list line, the
// blank lines, then the help and then the heading give way. Title, input and
// the effect of Enter always stay.
func (s *RepetitionsScreen) layout() repetitionsLayout {
	var l repetitionsLayout
	for i, suite := range s.defaults {
		for _, line := range s.wrapIndented(suite.String()) {
			l.list = append(l.list, line)
			l.owners = append(l.owners, i)
		}
	}
	l.head, l.foot = s.frame(true, true, true)
	l.room = len(l.list)
	if s.height <= 0 || len(l.head)+len(l.list)+len(l.foot) <= s.height {
		return l
	}

	l.scrolls = true
	notes := len(s.wrap(hiddenNote(len(s.defaults), "above"), s.styles.Muted)) +
		len(s.wrap(hiddenNote(len(s.defaults), "below"), s.styles.Muted))
	for _, keep := range []struct{ blanks, help, heading bool }{
		{true, true, true}, {false, true, true}, {false, false, true}, {false, false, false},
	} {
		l.head, l.foot = s.frame(keep.blanks, keep.help, keep.heading)
		l.room = s.height - len(l.head) - len(l.foot) - notes
		if l.room >= 1 {
			break
		}
	}
	l.room = max(l.room, 1)
	return l
}

// frame renders the lines above and below the suite list.
func (s *RepetitionsScreen) frame(blanks, help, heading bool) (head, foot []string) {
	gap := func(lines []string) []string {
		if blanks {
			return append(lines, "")
		}
		return lines
	}

	head = gap(s.wrap("Repetitions", s.styles.Title))
	input := s.entry.render("not set", s.styles.Selected)
	head = gap(append(head, strings.Split(listIndent+input, "\n")...))
	if heading && len(s.defaults) > 0 {
		head = append(head, s.wrap("Suite defaults", s.styles.Body)...)
	}

	if len(s.defaults) > 0 {
		foot = gap(foot)
	}
	foot = append(foot, s.wrap(s.enterEffect(), s.styles.Body)...)
	if help {
		text := repetitionsHelp
		if s.height > 0 {
			text += repetitionsMoves
		}
		foot = append(foot, s.wrap(text, s.styles.Help)...)
	}
	return head, foot
}

// wrap renders text as lines no wider than the screen.
func (s *RepetitionsScreen) wrap(text string, style lipgloss.Style) []string {
	if s.width > 0 {
		style = style.Width(s.width)
	}
	return strings.Split(style.Render(text), "\n")
}

// wrapIndented wraps a list entry and indents every line of it.
func (s *RepetitionsScreen) wrapIndented(text string) []string {
	style := s.styles.Body
	if s.width > 0 {
		style = style.Width(max(s.width-len(listIndent), 1))
	}
	lines := strings.Split(style.Render(text), "\n")
	for i := range lines {
		lines[i] = listIndent + lines[i]
	}
	return lines
}
