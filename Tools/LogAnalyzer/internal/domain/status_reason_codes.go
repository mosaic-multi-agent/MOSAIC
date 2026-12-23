package domain

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
)

var statusReasonCodeFormat = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)+$`)

// StatusReasonCodes is what one return said about the reasons for its status.
// The zero value is "unknown": it cannot be told what the return carried.
type StatusReasonCodes struct {
	known          bool
	codes          []string // distinct, ascending; nil when none
	malformed      []string // as written; nil when none or known only by number
	malformedCount int
}

// NewStatusReasonCodes returns a known value whose badly formatted values are kept
// as written. Both lists empty means "without a code".
func NewStatusReasonCodes(codes, malformed []string) StatusReasonCodes {
	c := NewCountedStatusReasonCodes(codes, len(malformed))
	if len(malformed) > 0 {
		c.malformed = slices.Clone(malformed)
	}
	return c
}

// NewCountedStatusReasonCodes returns a known value whose badly formatted values are
// known only by number. A number below 0 reads as 0.
func NewCountedStatusReasonCodes(codes []string, malformed int) StatusReasonCodes {
	c := StatusReasonCodes{known: true, malformedCount: max(malformed, 0)}
	for _, code := range codes {
		if IsStatusReasonCode(code) {
			c.codes = append(c.codes, code)
		}
	}
	slices.Sort(c.codes)
	c.codes = slices.Compact(c.codes)
	return c
}

// ParseStatusReasonCodes reads the raw JSON value of a readable response's
// status_reason_codes field. Empty input means the field is absent. Input that
// is not a JSON value reads as unknown.
func ParseStatusReasonCodes(raw []byte) StatusReasonCodes {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return NewStatusReasonCodes(nil, nil)
	}
	if !json.Valid(raw) {
		return StatusReasonCodes{}
	}
	entries := []json.RawMessage{raw}
	isList := raw[0] == '['
	if isList && json.Unmarshal(raw, &entries) != nil {
		return StatusReasonCodes{}
	}

	// Text and non-text entries that read the same are different values.
	type value struct {
		isText bool
		text   string
	}
	var codes, malformed []string
	seen := make(map[value]bool)
	for _, entry := range entries {
		v := value{text: string(entry)}
		if entry[0] == '"' {
			v.isText = json.Unmarshal(entry, &v.text) == nil
		}
		// A code standing alone instead of in a list is still badly formatted.
		if isList && v.isText && IsStatusReasonCode(v.text) {
			codes = append(codes, v.text)
		} else if !seen[v] {
			seen[v] = true
			malformed = append(malformed, v.text)
		}
	}
	return NewStatusReasonCodes(codes, malformed)
}

// IsStatusReasonCode reports whether s is in the required format.
func IsStatusReasonCode(s string) bool {
	return statusReasonCodeFormat.MatchString(s)
}

// IsKnown is false only for "unknown".
func (c StatusReasonCodes) IsKnown() bool {
	return c.known
}

// IsWithoutCode reports a known value with no codes and no badly formatted values.
func (c StatusReasonCodes) IsWithoutCode() bool {
	return c.known && len(c.codes) == 0 && c.malformedCount == 0
}

// Codes returns the codes, distinct and ascending; nil when none.
func (c StatusReasonCodes) Codes() []string {
	return slices.Clone(c.codes)
}

// Malformed returns the badly formatted values as written; nil when none or known
// only by number.
func (c StatusReasonCodes) Malformed() []string {
	return slices.Clone(c.malformed)
}

// MalformedCount is the number of badly formatted values; 0 when unknown.
func (c StatusReasonCodes) MalformedCount() int {
	return c.malformedCount
}
