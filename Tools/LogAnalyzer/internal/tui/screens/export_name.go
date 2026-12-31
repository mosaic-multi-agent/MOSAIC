package screens

// The display-name entry of the single-run digest export, shown below the path
// entry, and the question asked for a digest that also holds other runs.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/chrome"
	"mosaic-common/tui/kit/textwidth"
	"mosaic-common/tui/widgets"

	"mosaic-log-analyzer/internal/domain"
)

// nameEntryLabel is the label of the display-name entry.
const nameEntryLabel = "Display name:"

// entryPrompt precedes the value of an entry that does not have the focus; it
// matches the prompt of the focused one.
const entryPrompt = "> "

// nameEntry is the state of the display-name entry; input is nil when no name
// is asked for.
type nameEntry struct {
	input   *widgets.TextInput
	offered string // the normalised name the entry was pre-filled with
	focused bool   // the name entry, not the path entry, takes the typed keys
}

// OfferDisplayName adds the display-name entry, pre-filled with current. It is
// called only for the digest export of one run.
func (s *ExportScreen) OfferDisplayName(current string) {
	offered := domain.NormalizeDisplayName(current)
	input := widgets.NewTextInput(nameEntryLabel, "", s.width, textInputStyles(s.styles))
	input.SetValue(offered)
	s.name = nameEntry{input: input, offered: offered}
}

// DisplayName returns the normalised entry. changed is false when no entry is
// offered or it equals the pre-filled name; the caller then states no name.
func (s *ExportScreen) DisplayName() (name string, changed bool) {
	if s.name.input == nil {
		return "", false
	}
	name = domain.NormalizeDisplayName(s.name.input.Value())
	return name, name != s.name.offered
}

// AskUpdate is AskOverwrite for a target that also holds otherRuns other runs.
func (s *ExportScreen) AskUpdate(otherRuns int) {
	s.AskOverwrite()
	s.otherRuns = otherRuns
}

// updateEntries gives a message to the path and name entries: keys go to the
// focused one only, everything else (cursor blinking) to both.
func (s *ExportScreen) updateEntries(msg tea.Msg) tea.Cmd {
	key, isKey := msg.(tea.KeyMsg)
	if s.name.input == nil {
		return s.input.Update(msg)
	}
	if !isKey {
		return tea.Batch(s.input.Update(msg), s.name.input.Update(msg))
	}
	switch key.Type {
	case tea.KeyTab, tea.KeyShiftTab, tea.KeyUp, tea.KeyDown:
		s.name.focused = !s.name.focused
		return nil
	}
	if !s.name.focused {
		return s.input.Update(msg)
	}
	cmd := s.name.input.Update(msg)
	if !s.name.input.Done() {
		return cmd
	}
	// Enter in the name entry submits both: the path entry checks its value and
	// takes the focus when it is refused. Setting its value again keeps the
	// forwarded Enter from being read as part of a paste.
	s.name.input.Reset()
	s.name.focused = false
	s.input.SetValue(s.input.Value())
	return s.input.Update(msg)
}

// splitLines are the lines of a rendered block.
func splitLines(block string) []string { return strings.Split(block, "\n") }

// entryLines are the lines of the path entry and, when offered, the name entry.
func (s *ExportScreen) entryLines(width int) []string {
	s.input.Resize(width)
	if s.name.input == nil {
		return splitLines(s.input.View())
	}
	s.name.input.Resize(width)
	lines := s.oneEntryLines(s.input, "Digest file path:", !s.name.focused, width)
	return append(lines, s.oneEntryLines(s.name.input, nameEntryLabel, s.name.focused, width)...)
}

// oneEntryLines draws an entry. Only the focused one shows a cursor.
func (s *ExportScreen) oneEntryLines(input *widgets.TextInput, label string, focused bool, width int) []string {
	if focused {
		return splitLines(input.View())
	}
	styles := textInputStyles(s.styles)
	lines := []string{
		styles.Label.Render(textwidth.Truncate(label, width)),
		styles.Input.Render(textwidth.Truncate(entryPrompt+input.Value(), width)),
	}
	if msg := input.ErrMsg(); msg != "" {
		for _, l := range WrapText(msg, width) {
			lines = append(lines, styles.ErrMsg.Render(l))
		}
	}
	return lines
}

// entryKeys are the short help keys while the entries are being typed in.
func (s *ExportScreen) entryKeys() []tuicommon.HelpEntry {
	if s.name.input == nil {
		return exportPathKeys
	}
	return exportNamedKeys
}

// confirmKeys are the short help keys of the question about an existing file.
func (s *ExportScreen) confirmKeys() []tuicommon.HelpEntry {
	if s.otherRuns > 0 {
		return exportUpdateKeys
	}
	return exportConfirmKeys
}

// confirmGroups are the help-overlay keys of the question about an existing file.
func (s *ExportScreen) confirmGroups() []chrome.HelpGroup {
	if s.otherRuns > 0 {
		return exportUpdateOverlayGroups()
	}
	return exportOverlayGroups()
}

// confirmQuestion asks what to do about the existing file.
func (s *ExportScreen) confirmQuestion() string {
	if s.otherRuns > 0 {
		return fmt.Sprintf("%s already exists. Update this run in it? %d other run(s) stay in the file. (y/n)",
			s.path, s.otherRuns)
	}
	return s.path + " already exists. Overwrite? (y/n)"
}
