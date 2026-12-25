package tui

// Rendering of the saved-suite screens. Each fits the window: lists and long
// texts show the part around the cursor or the scroll position.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	tuicommon "mosaic-common/tui"

	"mosaic-agent-test/internal/savedsuite"
)

const savedStartFormat = "2006-01-02 15:04"

// viewSavedSuites renders any of the saved-suite screens.
func (m Model) viewSavedSuites() string {
	if m.saved == nil {
		return ""
	}
	switch m.screen {
	case ScreenSavedSuiteConfirm:
		title, help := m.savedConfirmFrame()
		return m.renderScreen(title, "", m.savedTextBody(m.savedConfirmLines(), title, help), help)
	case ScreenSavedSuiteNotice:
		title, help := m.saved.noticeTitle, savedNoticeHelp()
		return m.renderScreen(title, "", m.savedTextBody(m.saved.noticeLines, title, help), help)
	}
	return m.viewSavedList()
}

// savedBodyHeight is the number of lines left for the body of a screen.
func (m Model) savedBodyHeight(title string, help []tuicommon.HelpEntry) int {
	height := m.height
	if height <= 0 {
		height = tuicommon.DefaultHeight
	}
	width := m.contentWidth()
	frame := lipgloss.Height(tuicommon.RenderTitle(title, "", width, m.theme)) +
		lipgloss.Height(tuicommon.RenderStatus(m.statusMsg, m.statusError, width, m.theme)) +
		lipgloss.Height(tuicommon.RenderHelp(help, width, m.theme))
	return max(1, height-frame)
}

func (m Model) viewSavedList() string {
	const title = "Saved Suites"
	help := []tuicommon.HelpEntry{
		{Key: "up/down", Desc: "select"},
		{Key: "enter", Desc: "continue/reopen"},
		{Key: "r", Desc: "report"},
		{Key: "d", Desc: "delete"},
		{Key: "esc", Desc: "back"},
		{Key: tuicommon.GlobalKeys.Cancel.Help().Key, Desc: tuicommon.GlobalKeys.Cancel.Help().Desc},
	}
	v, width := m.saved, m.contentWidth()

	var body string
	switch {
	case v.loadErr != nil:
		body = tuicommon.Wrap("Cannot read the saved suites: "+v.loadErr.Error(), width)
	case v.loading && len(v.entries) == 0:
		body = tuicommon.Truncate("Loading saved suites...", width)
	case len(v.entries) == 0:
		body = tuicommon.Truncate("No saved suites.", width)
	default:
		visible := m.savedBodyHeight(title, help)
		first := max(0, v.cursor-visible+1)
		last := min(len(v.entries), first+visible)
		lines := make([]string, 0, visible)
		for i := first; i < last; i++ {
			prefix := "  "
			if i == v.cursor {
				prefix = "> "
			}
			lines = append(lines, prefix+savedEntryText(v.entries[i], width-len(prefix)))
		}
		body = strings.Join(lines, "\n")
	}
	return m.renderScreen(title, "", body, help)
}

func savedState(s savedsuite.Summary) string {
	switch {
	case s.Problem != "":
		return "damaged"
	case s.InUse:
		return "in use"
	case s.Done >= s.Planned:
		return "finished"
	}
	return "unfinished"
}

func savedProgress(s savedsuite.Summary) string {
	// A damaged suite whose header cannot be read has no planned repetitions.
	if s.Planned == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d", s.Done, s.Planned)
}

// savedEntryText is one line of the list, at most width wide. A damaged entry
// shows the same items as any other, followed by its problem, which only gets
// the room the items leave.
func savedEntryText(s savedsuite.Summary, width int) string {
	line := savedEntryItems(s, width)
	if s.Problem == "" {
		return line
	}
	room := width - utf8.RuneCountInString(line)
	if room <= len(": ") {
		return line
	}
	problem := strings.Join(strings.Fields(s.Problem), " ")
	return line + tuicommon.Truncate(": "+problem, room)
}

// savedEntryItems is the items of an entry, at most width wide. In a narrow
// window the longest texts are shortened first; progress and state are kept.
// The ID stands in for an unknown suite name.
func savedEntryItems(s savedsuite.Summary, width int) string {
	started := ""
	if !s.StartedAt.IsZero() {
		started = s.StartedAt.Local().Format(savedStartFormat)
	}
	texts := []string{cmp.Or(s.SuiteID, s.ID), cmp.Or(s.HarnessID, "-"), cmp.Or(s.Model, "-"), cmp.Or(started, "-")}
	tail := []string{savedProgress(s), savedState(s)}
	full := strings.Join(append(slices.Clone(texts), tail...), "  ")
	if utf8.RuneCountInString(full) <= width {
		return full
	}

	lengths := make([]int, len(texts))
	total := 0
	for i, t := range texts {
		lengths[i] = utf8.RuneCountInString(t)
		total += lengths[i]
	}
	// One space separates each of the texts and the two fixed columns.
	budget := width - len(texts) - 1 - len(tail[0]) - len(tail[1])
	for total > budget {
		longest := slices.Index(lengths, slices.Max(lengths))
		if lengths[longest] <= 1 {
			// Not even shortened texts fit: the progress leads so it stays.
			return tuicommon.Truncate(strings.Join(append(tail, texts...), " "), width)
		}
		lengths[longest]--
		total--
	}
	for i := range texts {
		texts[i] = tuicommon.Truncate(texts[i], lengths[i])
	}
	return strings.Join(append(texts, tail...), " ")
}

func (m Model) savedConfirmFrame() (string, []tuicommon.HelpEntry) {
	title, action := "Restart changed tests?", "restart and continue"
	if m.saved.deleting {
		title, action = "Delete saved suite?", "delete"
	}
	return title, []tuicommon.HelpEntry{
		{Key: "enter", Desc: action},
		{Key: "esc", Desc: "cancel"},
		{Key: "up/down", Desc: "scroll"},
	}
}

func savedNoticeHelp() []tuicommon.HelpEntry {
	return []tuicommon.HelpEntry{
		{Key: "esc", Desc: "back to the list"},
		{Key: "up/down", Desc: "scroll"},
	}
}

func (m Model) savedConfirmLines() []string {
	v := m.saved
	name := v.target.SuiteID
	if name == "" {
		name = v.target.ID
	}
	if v.deleting {
		return []string{
			"Suite: " + name,
			fmt.Sprintf("Progress: %s repetitions (%s)", savedProgress(v.target), savedState(v.target)),
			"The saved suite and its results are removed.",
		}
	}
	lines := []string{
		"Suite: " + name,
		"These tests changed. Their finished repetitions are dropped:",
	}
	for _, c := range v.changed {
		lines = append(lines, fmt.Sprintf("  %s: %d finished repetition(s)", c.ID, c.Finished))
	}
	return lines
}

// wrapSavedLines splits the texts into the lines of the window. Line breaks
// within a text are kept.
func (m Model) wrapSavedLines(texts []string) []string {
	var lines []string
	for _, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			if utf8.RuneCountInString(line) > m.contentWidth() {
				line = tuicommon.Wrap(line, m.contentWidth())
			}
			lines = append(lines, strings.Split(line, "\n")...)
		}
	}
	return lines
}

// savedTextBody is the visible part of a confirmation or notice.
func (m Model) savedTextBody(texts []string, title string, help []tuicommon.HelpEntry) string {
	lines := m.wrapSavedLines(texts)
	visible := m.savedBodyHeight(title, help)
	first := max(0, min(m.saved.scroll, len(lines)-visible))
	return strings.Join(lines[first:min(len(lines), first+visible)], "\n")
}

// maxSavedScroll is the furthest the current confirmation or notice scrolls.
func (m Model) maxSavedScroll() int {
	texts, title, help := m.saved.noticeLines, m.saved.noticeTitle, savedNoticeHelp()
	if m.screen == ScreenSavedSuiteConfirm {
		texts = m.savedConfirmLines()
		title, help = m.savedConfirmFrame()
	}
	return max(0, len(m.wrapSavedLines(texts))-m.savedBodyHeight(title, help))
}
