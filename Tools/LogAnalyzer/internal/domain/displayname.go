package domain

import (
	"strings"
	"unicode"
)

// NormalizeDisplayName returns s as a one-line name: every run of white space and
// control characters becomes one space, and the ends are trimmed. "" means no name.
func NormalizeDisplayName(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	return strings.Join(words, " ")
}

// RunNames are display names by run ID.
type RunNames map[string]string

// Of returns the name of a named run; "" for one without a name, the bucket or no run.
// Safe on a nil map.
func (n RunNames) Of(run RunRef) string {
	if run.Kind != RunNamed || run.ID == "" {
		return ""
	}
	return n[run.ID]
}

// RunNames returns the names of the report's named runs that have one; nil when none has.
func (r Report) RunNames() RunNames {
	var names RunNames
	for _, run := range r.Runs {
		if run.Run.Kind != RunNamed || run.DisplayName == "" {
			continue
		}
		if names == nil {
			names = RunNames{}
		}
		names[run.Run.ID] = run.DisplayName
	}
	return names
}
