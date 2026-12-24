package authoring

// Parsing of the two ways a task_messages entry names its dispatch: a position
// ("at"), or a selector by agent and artifact ("dispatch").

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"mosaic-agent-test/internal/domain"
)

// defaultDispatchTool is the tool name of a selector that declares none.
const defaultDispatchTool = "dispatch"

var selectorKnownFields = []string{"tool", "agent", "input_artifact", "output_artifact", "match"}

// selectorParser reports the diagnostics of one authored selector, each
// pointing below pointer.
type selectorParser struct {
	src     Source
	pointer string
	report  *Report
}

// applyDispatchReferences checks how each task_messages entry names its
// dispatch and sets the parsed selector on the matching assertion. messages
// holds one assertion per wire entry, in the same order.
func applyDispatchReferences(src Source, wire []wireTaskMessage, messages []domain.TaskMessageAssertion, report *Report) {
	for i, entry := range wire {
		p := selectorParser{src: src, pointer: fmt.Sprintf("assertions.task_messages[%d]", i), report: report}
		switch {
		case entry.At == nil && entry.Dispatch == nil:
			p.add("missing-dispatch-reference", "",
				`the entry names no dispatch; declare either "at" or "dispatch"`)
		case entry.Dispatch != nil && (entry.At != nil || entry.Identity != nil):
			p.add("conflicting-dispatch-reference", "",
				`"dispatch" cannot be combined with "at" or "identity"`)
		}
		if entry.At != nil && *entry.At < 1 {
			p.add("malformed-field", ".at", fmt.Sprintf(`"at" must be at least 1, got %d`, *entry.At))
		}
		if entry.Dispatch != nil {
			p.pointer += ".dispatch"
			sel := p.parse(entry.Dispatch)
			messages[i].Dispatch = &sel
		}
	}
}

func (p selectorParser) add(code, field, message string) {
	p.report.Add(Diagnostic{
		Severity: SeverityError,
		Code:     code,
		Path:     p.src.Path,
		Pointer:  p.pointer + field,
		Message:  message,
	})
}

func (p selectorParser) parse(raw map[string]any) domain.DispatchSelector {
	p.checkUnknownKeys(raw)

	sel := domain.DispatchSelector{
		Identity: domain.CollaboratorIdentity{ToolName: defaultDispatchTool},
	}
	if tool, ok := p.text(raw, "tool"); ok {
		sel.Identity.ToolName = tool
	}
	if agent, ok := p.text(raw, "agent"); ok {
		sel.Identity.AgentIdentity = agent
	} else if raw["agent"] == nil {
		p.add("missing-required-field", ".agent", `the selector names no "agent"`)
	}
	sel.Artifact = p.artifact(raw)
	sel.Match = p.match(raw)
	return sel
}

func (p selectorParser) checkUnknownKeys(raw map[string]any) {
	var unknown []string
	for key := range raw {
		if !slices.Contains(selectorKnownFields, key) {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		p.add("unknown-field", "."+key, fmt.Sprintf("unknown field %q", key))
	}
}

// text reads an optional non-empty string field. ok is false when the field is
// absent or malformed; only the latter is reported.
func (p selectorParser) text(raw map[string]any, key string) (string, bool) {
	value := raw[key]
	if value == nil {
		return "", false
	}
	text, ok := value.(string)
	if !ok || text == "" {
		p.add("malformed-field", "."+key, fmt.Sprintf("%q must be a non-empty string", key))
		return "", false
	}
	return text, true
}

func (p selectorParser) artifact(raw map[string]any) domain.ArtifactRef {
	input, output := raw["input_artifact"], raw["output_artifact"]
	switch {
	case input == nil && output == nil:
		p.add("missing-required-field", "",
			`the selector names no artifact; declare "input_artifact" or "output_artifact"`)
		return domain.ArtifactRef{}
	case input != nil && output != nil:
		p.add("malformed-field", "",
			`declare only one of "input_artifact" and "output_artifact"`)
		return domain.ArtifactRef{}
	case input != nil:
		return domain.ArtifactRef{Direction: domain.ArtifactInput, Spellings: p.spellings("input_artifact", input)}
	default:
		return domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: p.spellings("output_artifact", output)}
	}
}

// spellings accepts a string or a non-empty list of strings.
func (p selectorParser) spellings(key string, value any) []string {
	items, isList := value.([]any)
	if !isList {
		items = []any{value}
	}
	var out []string
	for _, item := range items {
		text, ok := item.(string)
		if !ok || text == "" {
			out = nil
			break
		}
		out = append(out, text)
	}
	if out == nil {
		p.add("malformed-field", "."+key,
			fmt.Sprintf("%q must be a non-empty string or a non-empty list of them", key))
	}
	return out
}

// match reads the optional 1-based match number; 0 means it was not declared.
func (p selectorParser) match(raw map[string]any) int {
	value := raw["match"]
	if value == nil {
		return 0
	}
	var n int
	switch v := value.(type) {
	case uint64:
		n = int(v)
	case int64:
		n = int(v)
	case int:
		n = v
	case float64: // JSON numbers
		if v == math.Trunc(v) {
			n = int(v)
		}
	}
	if n < 1 {
		p.add("malformed-field", ".match", fmt.Sprintf(`"match" must be a whole number of at least 1, got %v`, value))
		return 0
	}
	return n
}
