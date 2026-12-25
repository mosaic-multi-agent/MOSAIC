package screens

import (
	"strings"
	"time"
)

// BlockMaxWaitScreen edits the longest wait before a single try of a block.
type BlockMaxWaitScreen struct{ valueScreen[time.Duration] }

// NewBlockMaxWaitScreen creates a BlockMaxWaitScreen initialized to initial.
func NewBlockMaxWaitScreen(initial time.Duration, width int, styles Styles) *BlockMaxWaitScreen {
	return &BlockMaxWaitScreen{valueScreen[time.Duration]{
		value:  initial,
		entry:  newDraftEntry(width),
		width:  width,
		styles: styles,
		title:  "Longest Wait Between Tries",
		help:   "type a duration such as 30m or 1h  backspace delete  enter confirm  esc back",
		parse:  parseWait,
		format: FormatWait,
	}}
}

func parseWait(draft string) (time.Duration, string) {
	d, err := time.ParseDuration(draft)
	if err != nil || d <= 0 {
		return 0, "must be a duration above 0, such as 30m"
	}
	return d, ""
}

// FormatWait renders a duration without its trailing zero units: 30m, not
// 30m0s.
func FormatWait(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}
