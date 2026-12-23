package digest

import (
	"encoding/json"
	"slices"

	"mosaic-log-analyzer/internal/domain"
)

// encodeReasonCodes returns both values as nil when the codes are unknown, so the
// keys are omitted. A known return always writes the codes key, "[]" when it has
// none. Badly formatted values could hold any text, so only their number is written.
func encodeReasonCodes(c domain.StatusReasonCodes) (codes, malformed json.RawMessage) {
	if !c.IsKnown() {
		return nil, nil
	}
	list := c.Codes()
	if list == nil {
		list = []string{}
	}
	codes, err := json.Marshal(list)
	if err != nil {
		return nil, nil
	}
	if n := c.MalformedCount(); n > 0 {
		if malformed, err = json.Marshal(n); err != nil {
			return nil, nil
		}
	}
	return codes, malformed
}

// decodeReasonCodes reads the two stored values leniently: a missing or wrongly
// typed value gives unknown, never "without a code" and never an invalid digest.
func decodeReasonCodes(codes, malformed json.RawMessage) domain.StatusReasonCodes {
	var list []string
	// A null codes value leaves the list nil; an empty array does not.
	if json.Unmarshal(codes, &list) != nil || list == nil {
		return domain.StatusReasonCodes{}
	}
	if slices.ContainsFunc(list, func(code string) bool { return !domain.IsStatusReasonCode(code) }) {
		return domain.StatusReasonCodes{}
	}
	if len(malformed) == 0 {
		return domain.NewStatusReasonCodes(list, nil)
	}
	var count *int
	if json.Unmarshal(malformed, &count) != nil || count == nil || *count < 0 {
		return domain.StatusReasonCodes{}
	}
	return domain.NewCountedStatusReasonCodes(list, *count)
}
