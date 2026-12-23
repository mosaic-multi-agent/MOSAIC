package screens

import (
	"strconv"
	"strings"
	"unicode"

	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
)

// The text form of the reason codes of one return, shared by every place that
// shows the reason codes of a single dispatch.

const (
	reasonLinePrefix     = "Reason codes: "
	unknownReasonText    = "codes unknown"
	malformedValueWidth  = 60
	reasonCodesSeparator = ", "
)

// reasonCodesText is what a return says about the reasons for its status, on one
// line. It is empty for an open invocation and for a return without codes.
func reasonCodesText(inv domain.Invocation) string {
	c := inv.ReasonCodes
	switch {
	case inv.State == domain.InvocationOpen:
		return ""
	case !c.IsKnown():
		return unknownReasonText
	}
	var parts []string
	if codes := c.Codes(); len(codes) > 0 {
		parts = append(parts, strings.Join(codes, reasonCodesSeparator))
	}
	if n := c.MalformedCount(); n > 0 {
		parts = append(parts, malformedText(c.Malformed(), n))
	}
	return strings.Join(parts, "; ")
}

// malformedText lists the badly formatted values as written, or only their number
// when the text was not kept.
func malformedText(values []string, count int) string {
	if len(values) == 0 {
		return strconv.Itoa(count) + " badly formatted"
	}
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = quotedReasonValue(v)
	}
	return "badly formatted: " + strings.Join(quoted, reasonCodesSeparator)
}

// quotedReasonValue is a logged value between quotes, escaped onto one line and
// shortened when very long.
func quotedReasonValue(v string) string {
	return `"` + textwidth.Truncate(escapeControls(v), malformedValueWidth) + `"`
}

// escapeControls shows control characters and line breaks as visible escapes and
// leaves everything else unchanged.
func escapeControls(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			b.WriteString(strings.Trim(strconv.QuoteRune(r), "'"))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// wrapKeepingSpaces breaks a line at its spaces to fit width cells, keeping the
// spacing within a line as it is, since logged values are shown as written.
func wrapKeepingSpaces(s string, width int) []string {
	var out []string
	line := ""
	for i, word := range strings.Split(s, " ") {
		switch {
		case i == 0:
			line = word
		case textwidth.Of(line)+1+textwidth.Of(word) <= width:
			line += " " + word
		default:
			out = append(out, line)
			line = word
		}
		for width > 0 && textwidth.Of(line) > width {
			head, rest := cutCells(line, width)
			out = append(out, head)
			line = rest
		}
	}
	return append(out, line)
}
