package analysis_test

// Shared builders and lookups for the group comparison tests. They build on the
// rework and status reason builders, so an input-only dispatch of N tokens costs
// N*3000 nanodollars and a dispatch built without explicit times is closed.

import (
	"fmt"
	"testing"

	"mosaic-log-analyzer/internal/analysis"
	"mosaic-log-analyzer/internal/domain"
)

// gcRun describes one run of a group comparison scenario.
type gcRun struct {
	id          string
	provisional bool
	orchTokens  int64
	dispatches  []srDispatch
}

func gcID(n int) string { return fmt.Sprintf("202601%02dT000000Z-%04d", n, n) }

func gcOf(n int, dispatches ...srDispatch) gcRun {
	return gcRun{id: gcID(n), dispatches: dispatches}
}

// gcRepeat is count closed one-token dispatches of one type and status.
func gcRepeat(typ, status string, count int) []srDispatch {
	out := make([]srDispatch, count)
	for i := range out {
		id := domain.AgentInstanceID(fmt.Sprintf("%s-%s-%d", typ, status, i))
		out[i] = srCoded(id, typ, status, 1)
	}
	return out
}

// gcMix joins the dispatches of several gcRepeat calls into one run.
func gcMix(n int, parts ...[]srDispatch) gcRun {
	var all []srDispatch
	for _, p := range parts {
		all = append(all, p...)
	}
	return gcOf(n, all...)
}

func gcAggregate(runs ...gcRun) domain.Aggregate {
	var agg domain.Aggregate
	for _, spec := range runs {
		plain := make([]rwDispatch, len(spec.dispatches))
		for i, d := range spec.dispatches {
			plain[i] = d.rwDispatch
		}
		var orch []domain.InvocationUsage
		if spec.orchTokens > 0 {
			orch = rwInputUsage("orch", spec.orchTokens)
		}
		run := rwAggregate(rwRun{id: spec.id, provisional: spec.provisional, orch: orch, dispatches: plain}).Runs[0]
		for i, d := range spec.dispatches {
			run.Activity.Invocations[i].ReasonCodes = d.reasons
		}
		agg.Runs = append(agg.Runs, run)
	}
	return agg
}

func gcReport(t *testing.T, runs ...gcRun) domain.Report {
	t.Helper()
	return rwPriceReport(t, gcAggregate(runs...))
}

func gcGroup(name string, runs ...int) domain.RunGroup {
	g := domain.RunGroup{Name: name}
	for _, n := range runs {
		g.RunIDs = append(g.RunIDs, gcID(n))
	}
	return g
}

func gcCompare(t *testing.T, report domain.Report, groups ...domain.RunGroup) domain.GroupComparison {
	t.Helper()
	cmp := analysis.CompareGroups(report, groups)
	if len(cmp.Groups) != len(groups) {
		t.Fatalf("comparison has %d groups, want %d", len(cmp.Groups), len(groups))
	}
	return cmp
}

func gcType(t *testing.T, cmp domain.GroupComparison, agentType string) domain.ComparedAgentType {
	t.Helper()
	for _, c := range cmp.Types {
		if c.AgentType == agentType {
			if len(c.Groups) != len(cmp.Groups) {
				t.Fatalf("type %q has %d group entries, want %d", agentType, len(c.Groups), len(cmp.Groups))
			}
			return c
		}
	}
	t.Fatalf("comparison has no agent type %q among %v", agentType, gcTypeNames(cmp))
	return domain.ComparedAgentType{}
}

func gcTypeNames(cmp domain.GroupComparison) []string {
	var out []string
	for _, c := range cmp.Types {
		out = append(out, c.AgentType)
	}
	return out
}

// gcIn returns one type's entry for the group at the given position.
func gcIn(t *testing.T, cmp domain.GroupComparison, agentType string, group int) domain.AgentTypeInGroup {
	t.Helper()
	return gcType(t, cmp, agentType).Groups[group]
}

// gcSpread returns the spread of one status of a type in a group.
func gcSpread(t *testing.T, cmp domain.GroupComparison, agentType, status string, group int) domain.StatusSpread {
	t.Helper()
	c := gcType(t, cmp, agentType)
	for i, code := range c.StatusCodes {
		if code == status {
			if len(c.Groups[group].Spreads) != len(c.StatusCodes) {
				t.Fatalf("type %q has %d spreads, want one per status of %v", agentType, len(c.Groups[group].Spreads), c.StatusCodes)
			}
			return c.Groups[group].Spreads[i]
		}
	}
	t.Fatalf("type %q has no status %q among %v", agentType, status, c.StatusCodes)
	return domain.StatusSpread{}
}

// assertShare compares a ratio by value; it must be defined.
func assertShare(t *testing.T, name string, got domain.Ratio, num, den int64) {
	t.Helper()
	if got.Denominator == 0 || got.Numerator*den != num*got.Denominator {
		t.Errorf("%s = %d/%d, want the value %d/%d", name, got.Numerator, got.Denominator, num, den)
	}
}

func assertUndefined(t *testing.T, name string, got domain.Ratio) {
	t.Helper()
	if got.Denominator != 0 {
		t.Errorf("%s = %d/%d, want undefined", name, got.Numerator, got.Denominator)
	}
}
