package domain

import (
	"bytes"
	"encoding/json"
	"strings"
)

// AgentInstanceIDPlaceholder stands, in authored replies and file content, for
// the ID the orchestrator sent in the dispatch being answered.
const AgentInstanceIDPlaceholder = "{agent_instance_id}"

// PlaceholderValues are the run-time values of the authored placeholders.
type PlaceholderValues struct {
	RunID           string
	AgentInstanceID string
}

// Expand replaces the placeholders in plain text. An empty value leaves its
// placeholder in place, and an inserted value is not expanded again.
func (v PlaceholderValues) Expand(text string) string {
	return v.replace(text, func(value string) string { return value })
}

// ExpandJSON replaces them in JSON text, escaping values for a JSON string.
func (v PlaceholderValues) ExpandJSON(text string) string {
	return v.replace(text, escapeForJSONString)
}

func (v PlaceholderValues) replace(text string, encode func(string) string) string {
	var pairs []string
	if v.RunID != "" {
		pairs = append(pairs, RunIDPlaceholder, encode(v.RunID))
	}
	if v.AgentInstanceID != "" {
		pairs = append(pairs, AgentInstanceIDPlaceholder, encode(v.AgentInstanceID))
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// escapeForJSONString returns value as it is written between the quotes of a
// JSON string, leaving <, > and & as they are.
func escapeForJSONString(value string) string {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	// Encoding a string into a buffer cannot fail.
	_ = encoder.Encode(value)
	quoted := strings.TrimSuffix(buf.String(), "\n")
	return quoted[1 : len(quoted)-1]
}
