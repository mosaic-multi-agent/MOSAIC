package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

// How the dispatches of an agent type ended, on lines under the type's row.

const (
	statusLineIndent    = "    "
	statusLineSeparator = ", "
)

// statusEntry is one figure of a status line.
type statusEntry struct {
	text  string
	style lipgloss.Style
}

// outcomeEntries lists every returned status with its count and share of the
// returns, then the dispatches without a status and the open ones when there
// are any.
func outcomeEntries(o domain.StatusOutcomes, theme tuicommon.Theme) []statusEntry {
	entry := func(role tuicommon.StyleRole, text string) statusEntry {
		return statusEntry{text: text, style: theme.Style(role)}
	}
	var out []statusEntry
	for _, c := range o.Codes {
		out = append(out, entry(statusCodeRole(c.Code), fmt.Sprintf("%s %s (%s)", escapeControls(c.Code),
			formatGrouped(int64(c.Dispatches)), sharePercentText(int64(c.Dispatches), int64(o.Returned), true))))
	}
	if o.Returned == 0 {
		out = append(out, entry(tuicommon.RoleSignalMuted, "status "+AbsentMarker))
	}
	if o.NoStatus > 0 {
		out = append(out, entry(tuicommon.RoleSignalWarning, NoStatusLabel+" "+formatGrouped(int64(o.NoStatus))))
	}
	if o.Open > 0 {
		out = append(out, entry(tuicommon.RoleSignalWarning, OpenLabel+" "+formatGrouped(int64(o.Open))))
	}
	return out
}

// statusOutcomeLines draws the entries on as many lines as the width needs; no
// entry is dropped.
func statusOutcomeLines(o domain.StatusOutcomes, width int, st Styles) []string {
	if o.Returned+o.NoStatus+o.Open == 0 {
		return nil
	}
	room := max(width-len(statusLineIndent), 1)
	var out []string
	var line strings.Builder
	used := 0
	flush := func() {
		if used > 0 {
			out = append(out, statusLineIndent+line.String())
			line.Reset()
			used = 0
		}
	}
	for _, e := range outcomeEntries(o, st.Theme) {
		need := textwidth.Of(e.text)
		if used > 0 && used+len(statusLineSeparator)+need+1 > room {
			line.WriteString(",")
			flush()
		}
		if used > 0 {
			line.WriteString(statusLineSeparator)
			used += len(statusLineSeparator)
		}
		if need <= room {
			line.WriteString(e.style.Render(e.text))
			used += need
			continue
		}
		parts := WrapText(e.text, room)
		for i, part := range parts {
			line.WriteString(e.style.Render(part))
			used += textwidth.Of(part)
			if i < len(parts)-1 {
				flush()
			}
		}
	}
	flush()
	return out
}
