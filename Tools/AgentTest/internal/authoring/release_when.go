package authoring

// Parsing of a stub's release_when block, which holds its reply back until
// other dispatches have all started or all finished.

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
// does not name exactly one event and its dispatches.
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

// awaited reads the value of an event: one selector or a list of selectors.
func (p selectorParser) awaited(event domain.ReleaseEvent, value any) *domain.ReleaseCondition {
	p.pointer += "." + string(event)

	var selectors []domain.DispatchSelector
	switch v := value.(type) {
	case map[string]any:
		selectors = []domain.DispatchSelector{p.parse(v)}
	case []any:
		if len(v) == 0 {
			p.add("malformed-field", "", fmt.Sprintf("%q must name at least one dispatch", event))
			return nil
		}
		selectors = p.parseEach(v)
	default:
		p.add("malformed-field", "", fmt.Sprintf("%q must name a dispatch or a list of dispatches", event))
	}
	if selectors == nil {
		return nil
	}
	return &domain.ReleaseCondition{Event: event, Dispatches: selectors}
}

// parseEach reads every entry of a list, so that all mistakes are reported. It
// returns nil when an entry is no selector object.
func (p selectorParser) parseEach(entries []any) []domain.DispatchSelector {
	selectors := make([]domain.DispatchSelector, 0, len(entries))
	for i, entry := range entries {
		item := p
		item.pointer += fmt.Sprintf("[%d]", i)
		raw, ok := entry.(map[string]any)
		if !ok {
			item.add("malformed-field", "", "the entry must name a dispatch")
			continue
		}
		selectors = append(selectors, item.parse(raw))
	}
	if len(selectors) != len(entries) {
		return nil
	}
	return selectors
}
