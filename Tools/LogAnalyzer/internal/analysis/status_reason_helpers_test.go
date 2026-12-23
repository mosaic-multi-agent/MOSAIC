package analysis_test

// Shared builders and lookups for the status reason figure tests. They build on
// the rework builders, so an input-only return of N tokens costs N*3000
// nanodollars.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// srDispatch is one dispatch together with what its return said about reasons.
type srDispatch struct {
	rwDispatch
	reasons domain.StatusReasonCodes
}

// srCoded is a closed dispatch whose return carried the given codes; with no
// codes it is a return without a code.
func srCoded(id domain.AgentInstanceID, typ, status string, tokens int64, codes ...string) srDispatch {
	return srWith(id, typ, status, tokens, domain.NewStatusReasonCodes(codes, nil))
}

func srWith(id domain.AgentInstanceID, typ, status string, tokens int64, reasons domain.StatusReasonCodes) srDispatch {
	return srDispatch{rwDispatch: rwClosed(id, typ, status, 0, 10, tokens), reasons: reasons}
}

// srOpen is a dispatch that has not returned.
func srOpen(id domain.AgentInstanceID, typ string, tokens int64) srDispatch {
	return srDispatch{rwDispatch: rwOpen(id, typ, 0, tokens)}
}

// srUsing replaces the usage records of a dispatch.
func srUsing(d srDispatch, usage ...domain.InvocationUsage) srDispatch {
	d.usage = usage
	return d
}

// srCall is an input-only request of the given provider and model.
func srCall(recordID string, provider domain.ProviderID, model domain.ModelID, tokens int64) domain.InvocationUsage {
	u := ctxInputOnlyCall(recordID, 0, tokens, 0)
	u.Provider = provider
	u.Model = model
	return u
}

// srNoUsage is the entry a return leaves when its end reported no token usage.
// It marks the usage as missing and is not a request.
func srNoUsage(model domain.ModelID) domain.InvocationUsage {
	u := srCall("", "", model, 0)
	u.Usage = domain.TokenUsage{}
	return u
}

func srAggregate(dispatches ...srDispatch) domain.Aggregate {
	plain := make([]rwDispatch, len(dispatches))
	for i, d := range dispatches {
		plain[i] = d.rwDispatch
	}
	agg := rwAggregate(rwRun{id: ctxRunID, dispatches: plain})
	for i, d := range dispatches {
		agg.Runs[0].Activity.Invocations[i].ReasonCodes = d.reasons
	}
	return agg
}

func srPrice(t *testing.T, dispatches ...srDispatch) domain.RunReport {
	t.Helper()
	return rwPrice(t, srAggregate(dispatches...), ctxRunID)
}

func srFigures(t *testing.T, dispatches ...srDispatch) domain.StatusReasonFigures {
	t.Helper()
	return srPrice(t, dispatches...).StatusReasons
}

func srFindLevel(levels []domain.StatusReason, code string) (domain.StatusReason, bool) {
	for _, level := range levels {
		if level.Code == code {
			return level, true
		}
		if found, ok := srFindLevel(level.Children, code); ok {
			return found, true
		}
	}
	return domain.StatusReason{}, false
}

// srLevel returns the tree level with the given full code, at any depth.
func srLevel(t *testing.T, f domain.StatusReasonFigures, code string) domain.StatusReason {
	t.Helper()
	level, ok := srFindLevel(f.Tree, code)
	if !ok {
		t.Fatalf("no level %q in the tree %v", code, srCodesInOrder(f.Tree))
	}
	return level
}

// srCodesInOrder lists the codes of the tree depth first, in list order.
func srCodesInOrder(levels []domain.StatusReason) []string {
	var out []string
	for _, level := range levels {
		out = append(out, level.Code)
		out = append(out, srCodesInOrder(level.Children)...)
	}
	return out
}

// srReturnCounts maps every level of the tree to its number of returns.
func srReturnCounts(levels []domain.StatusReason) map[string]int {
	out := map[string]int{}
	for _, level := range levels {
		out[level.Code] = level.Returns.Invocations
		for code, n := range srReturnCounts(level.Children) {
			out[code] = n
		}
	}
	return out
}

func srAssertCounts(t *testing.T, f domain.StatusReasonFigures, want map[string]int) {
	t.Helper()
	if got := srReturnCounts(f.Tree); !reflect.DeepEqual(got, want) {
		t.Errorf("returns per level = %v, want %v", got, want)
	}
}

// srStatusRow is the comparable part of a status group.
type srStatusRow struct {
	kind    domain.StatusKind
	code    string
	returns int
}

func srStatusRows(groups []domain.StatusGroup) []srStatusRow {
	var out []srStatusRow
	for _, g := range groups {
		out = append(out, srStatusRow{g.Kind, g.Code, g.Figures.Invocations})
	}
	return out
}

// srTypeRow is the comparable part of an agent type split.
type srTypeRow struct {
	agentType string
	returns   int
}

func srTypeRows(groups []domain.AgentTypeReturns) []srTypeRow {
	var out []srTypeRow
	for _, g := range groups {
		out = append(out, srTypeRow{g.AgentType, g.Figures.Invocations})
	}
	return out
}
