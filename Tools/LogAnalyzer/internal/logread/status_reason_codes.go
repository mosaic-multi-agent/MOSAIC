package logread

import (
	"encoding/json"
	"regexp"
	"strings"

	"mosaic-log-analyzer/internal/domain"
)

// statusMention matches what the loggers take a status from: the status_code
// name followed by a quoted upper-case value.
var statusMention = regexp.MustCompile(
	`status_code[\s\v\p{Z}]*["']?[\s\v\p{Z}]*[:=][\s\v\p{Z}]*["'][A-Z_]+["']`)

// readReasonCodes reads the reason codes of the object in the response text that
// gave the logged status. Every doubt, including a response that is absent or
// not text, yields unknown. Nothing else of the response is kept.
func readReasonCodes(status string, response json.RawMessage) domain.StatusReasonCodes {
	var unknown domain.StatusReasonCodes
	var text string
	if status == "" || len(response) == 0 || json.Unmarshal(response, &text) != nil {
		return unknown
	}
	mention, found := lastStatusMention(text)
	if !found {
		return unknown
	}
	object, objectStatus, found := enclosingStatusObject(text, mention)
	if !found || objectStatus != status {
		return unknown
	}
	return domain.ParseStatusReasonCodes(object["status_reason_codes"])
}

// lastStatusMention returns the offset of the last status mention in text.
func lastStatusMention(text string) (int, bool) {
	matches := statusMention.FindAllStringIndex(text, -1)
	for i := len(matches) - 1; i >= 0; i-- {
		start := matches[i][0]
		if start == 0 || !isNameByte(text[start-1]) {
			return start, true
		}
	}
	return 0, false
}

// isNameByte reports whether b makes an adjacent status_code part of a longer name.
func isNameByte(b byte) bool {
	return b == '_' || ('0' <= b && b <= '9') || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

// enclosingStatusObject finds the innermost JSON object around the offset that
// parses and has a text member status_code of its own.
func enclosingStatusObject(text string, offset int) (map[string]json.RawMessage, string, bool) {
	for start := strings.LastIndexByte(text[:offset], '{'); start >= 0; start = strings.LastIndexByte(text[:start], '{') {
		if !opensMember(text[start+1:]) {
			continue
		}
		var raw json.RawMessage
		if json.NewDecoder(strings.NewReader(text[start:])).Decode(&raw) != nil || start+len(raw) <= offset {
			continue
		}
		var object map[string]json.RawMessage
		if json.Unmarshal(raw, &object) != nil {
			continue
		}
		var status *string
		if json.Unmarshal(object["status_code"], &status) == nil && status != nil {
			return object, *status, true
		}
	}
	return nil, "", false
}

// opensMember reports whether the text after a brace starts a member name. Only
// such a brace can open an object with members, and checking it first keeps
// long runs of braces from being parsed one by one.
func opensMember(rest string) bool {
	return strings.HasPrefix(strings.TrimLeft(rest, " \t\r\n"), `"`)
}
