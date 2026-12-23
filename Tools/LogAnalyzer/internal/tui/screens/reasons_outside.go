package screens

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"mosaic-log-analyzer/internal/domain"
)

// The parts of the reasons page outside the tree: returns without a code, badly
// formatted values and returns with unknown codes. Each is left out when it has
// nothing to count.

const noCodeCauseNote = "none defined, none applied, or forgotten; the logs do not tell which"

// wrappedLines wraps a line of logged or counted text to the width.
func wrappedLines(style lipgloss.Style, width int, text string) []string {
	var out []string
	for _, l := range wrapKeepingSpaces(text, width) {
		out = append(out, style.Render(l))
	}
	return out
}

// withoutCodeLines counts the returns without a code by status and agent type.
func withoutCodeLines(w domain.ReturnsWithoutCode, width int, st Styles) []string {
	byStatus := make([]string, len(w.ByStatus))
	for i, g := range w.ByStatus {
		byStatus[i] = fmt.Sprintf("%s %d", escapeControls(statusName(g)), g.Figures.Invocations)
	}
	byType := make([]string, len(w.ByAgentType))
	for i, a := range w.ByAgentType {
		byType[i] = fmt.Sprintf("%s %d", escapeControls(typeLabel(a.AgentType)), a.Figures.Invocations)
	}
	out := []string{""}
	out = append(out, wrappedLines(st.Subtitle, width, fmt.Sprintf("Returns without a code: %d", w.Figures.Invocations))...)
	out = append(out, wrappedLines(st.Body, width, "  By status: "+strings.Join(byStatus, ", "))...)
	out = append(out, wrappedLines(st.Body, width, "  By agent type: "+strings.Join(byType, ", "))...)
	return append(out, noteLines(width, st, noCodeCauseNote)...)
}

// outsideLines are the parts that also show when no return has a code.
func (p *reasonsPage) outsideLines(width int, st Styles) []string {
	var out []string
	if m := p.figures.Malformed; m.Count > 0 {
		out = append(out, malformedLines(m, width, st)...)
	}
	if u := p.figures.Unknown; u.Returns > 0 {
		text := fmt.Sprintf("Returns with unknown codes: %d", u.Returns)
		if p.scope.acrossRuns {
			text += fmt.Sprintf(" in %d runs", u.Runs)
		}
		out = append(out, "")
		out = append(out, wrappedLines(st.Subtitle, width, text)...)
	}
	return out
}

// malformedLines lists the badly formatted values as written with the number of
// returns that carried each.
func malformedLines(m domain.MalformedReasonCodes, width int, st Styles) []string {
	out := []string{""}
	out = append(out, wrappedLines(st.Subtitle, width, fmt.Sprintf("Badly formatted codes: %d in %d returns", m.Count, m.Returns))...)
	for _, v := range m.Values {
		out = append(out, wrappedLines(st.Body, width, fmt.Sprintf("  %s  %s", quotedReasonValue(v.Text), countLabel(v.Returns, "return")))...)
	}
	if m.TextNotKept > 0 {
		out = append(out, wrappedLines(st.Body, width, fmt.Sprintf("  %d kept only as a number", m.TextNotKept))...)
	}
	return out
}
