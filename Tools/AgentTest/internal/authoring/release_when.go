package authoring

// Parsing of a stub's release_when block, which holds its reply back until
// another dispatch has started or finished.

import (
	"encoding/json"
	"fmt"
	"sort"

	"mosaic-agent-test/internal/domain"
)

// parseReleaseConditions sets the condition each stub declares on the matching
// entry of stubs. data is the whole document, already known to decode into the
// wire form.
func parseReleaseConditions(src Source, data []byte, stubs []domain.Stub, report *Report) {
	var doc struct {
		Stubs []map[string]any `json:"stubs"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		report.Add(Diagnostic{
			Severity: SeverityError,
			Code:     "malformed-document",
			Path:     src.Path,
			Message:  err.Error(),
		})
		return
	}

	for i, entry := range doc.Stubs {
		value, present := entry["release_when"]
		if !present || i >= len(stubs) {
			continue
		}
		p := selectorParser{src: src, pointer: fmt.Sprintf("stubs[%d].release_when", i), report: report}
		stubs[i].ReleaseWhen = p.releaseCondition(value)
	}
}

// releaseCondition reads one release_when value. It returns nil when the value
// does not name exactly one event and its dispatch.
func (p selectorParser) releaseCondition(value any) *domain.ReleaseCondition {
	raw, ok := value.(map[string]any)
	if !ok {
		p.add("malformed-field", "", `"release_when" must be an object`)
		return nil
	}

	var unknown []string
	for key := range raw {
		if key != string(domain.ReleaseOnStarted) && key != string(domain.ReleaseOnFinished) {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		p.add("unknown-field", "."+key, fmt.Sprintf("unknown field %q", key))
	}

	started, hasStarted := raw[string(domain.ReleaseOnStarted)]
	finished, hasFinished := raw[string(domain.ReleaseOnFinished)]
	switch {
	case hasStarted && hasFinished:
		p.add("malformed-field", "", `declare only one of "started" and "finished"`)
	case hasStarted:
		return p.awaited(domain.ReleaseOnStarted, started)
	case hasFinished:
		return p.awaited(domain.ReleaseOnFinished, finished)
	default:
		p.add("missing-required-field", "", `"release_when" names no event; declare "started" or "finished"`)
	}
	return nil
}

func (p selectorParser) awaited(event domain.ReleaseEvent, value any) *domain.ReleaseCondition {
	p.pointer += "." + string(event)
	raw, ok := value.(map[string]any)
	if !ok {
		p.add("malformed-field", "", fmt.Sprintf("%q must name a dispatch", event))
		return nil
	}
	return &domain.ReleaseCondition{Event: event, Dispatch: p.parse(raw)}
}
