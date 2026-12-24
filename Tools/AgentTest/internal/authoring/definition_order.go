package authoring

// Parsing of dispatch_order assertions: each entry names the dispatch that must
// come second ("dispatch") and the one it must wait for ("after").

import (
	"fmt"
	"sort"

	"mosaic-agent-test/internal/domain"
)

// parseDispatchOrder converts the authored entries. It keeps nil (not
// declared) and empty (declared with no entries) apart.
func parseDispatchOrder(src Source, wire []map[string]any, report *Report) []domain.DispatchOrderAssertion {
	if wire == nil {
		return nil
	}
	out := make([]domain.DispatchOrderAssertion, len(wire))
	for i, entry := range wire {
		p := selectorParser{src: src, pointer: fmt.Sprintf("assertions.dispatch_order[%d]", i), report: report}
		p.checkOrderEntryKeys(entry)
		out[i] = domain.DispatchOrderAssertion{
			Dispatch: p.orderSelector(entry, "dispatch"),
			After:    p.orderSelector(entry, "after"),
		}
	}
	return out
}

func (p selectorParser) checkOrderEntryKeys(entry map[string]any) {
	var unknown []string
	for key := range entry {
		if key != "dispatch" && key != "after" {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		p.add("unknown-field", "."+key, fmt.Sprintf("unknown field %q", key))
	}
}

// orderSelector reads one of the two required selectors of an entry.
func (p selectorParser) orderSelector(entry map[string]any, key string) domain.DispatchSelector {
	value := entry[key]
	if value == nil {
		p.add("missing-required-field", "."+key, fmt.Sprintf("the entry declares no %q", key))
		return domain.DispatchSelector{}
	}
	raw, ok := value.(map[string]any)
	if !ok {
		p.add("malformed-field", "."+key, fmt.Sprintf("%q must be a mapping", key))
		return domain.DispatchSelector{}
	}
	p.pointer += "." + key
	return p.parse(raw)
}
