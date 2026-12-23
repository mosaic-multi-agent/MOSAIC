package cli_test

// Tests for the per-run reason figures in the report JSON (EncodeReport): the
// key status_reasons on every run object.
//
// Rules under test:
//   - The reason tree gives, for each level, runs, returns, status split,
//     reporting agent types, models, likely-rework figures and children.
//   - Next to the tree: returns without a code, badly formatted values and
//     returns with unknown codes.
//   - The three interpretation flags are true.
//   - Partial money and unpriced models stay visible.

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const srReasonsKey = "status_reasons"

var (
	srFigureKeys  = []string{"invocations", "totals", "unpriced_models", "missing_usage", "open"}
	srSectionKeys = []string{
		"returns", "tree", "without_code", "malformed", "unknown",
		"reporters_are_not_the_source", "costs_overlap", "likely_rework_heuristic",
	}
	srLevelKeys = []string{
		"code", "runs", "returns", "by_status", "reported_by", "reported_on_models", "likely_rework", "children",
	}
)

// srGroup returns figures of n returns costing nanos.
func srGroup(n int, nanos int64) domain.GroupFigures {
	return domain.GroupFigures{Invocations: n, Totals: vwTotals(nanos, true)}
}

// srPartialGroup returns figures whose money is incomplete.
func srPartialGroup(n int, nanos int64) domain.GroupFigures {
	return domain.GroupFigures{
		Invocations:    n,
		Totals:         vwTotals(nanos, false),
		UnpricedModels: []domain.PricingKey{{Model: "m-unpriced"}},
		MissingUsage:   1,
	}
}

func srFigures() domain.StatusReasonFigures {
	leaf := domain.StatusReason{
		Code:         "tests.false_green",
		Runs:         1,
		Returns:      srPartialGroup(2, 2_000_000),
		ByStatus:     []domain.StatusGroup{{Kind: domain.StatusNone, Figures: srGroup(2, 2_000_000)}},
		ByAgentType:  []domain.AgentTypeReturns{{AgentType: "", Figures: srGroup(2, 2_000_000)}},
		LikelyRework: domain.GroupFigures{Invocations: 1, Open: 1},
	}
	top := domain.StatusReason{
		Code:    "tests",
		Runs:    1,
		Returns: srGroup(3, 3_000_000),
		ByStatus: []domain.StatusGroup{
			{Kind: domain.StatusReported, Code: "COMPLETED_NEEDS_ACTION", Figures: srGroup(3, 3_000_000)},
		},
		ByAgentType: []domain.AgentTypeReturns{{AgentType: "test-reviewer", Figures: srGroup(3, 3_000_000)}},
		ByModel: []domain.ModelFigures{
			{Model: "m-a", Provider: "acme", Priced: true, Requests: 4, Totals: vwTotals(3_000_000, true)},
		},
		LikelyRework: srPartialGroup(2, 7_000_000),
		Children:     []domain.StatusReason{leaf},
	}
	return domain.StatusReasonFigures{
		Returns: 12,
		Tree:    []domain.StatusReason{top},
		WithoutCode: domain.ReturnsWithoutCode{
			Figures:     srGroup(5, 5_000_000),
			ByStatus:    []domain.StatusGroup{{Kind: domain.StatusReported, Code: "SUCCESS", Figures: srGroup(5, 5_000_000)}},
			ByAgentType: []domain.AgentTypeReturns{{AgentType: "planner", Figures: srGroup(5, 5_000_000)}},
		},
		Malformed: domain.MalformedReasonCodes{
			Values:      []domain.MalformedReasonCode{{Text: "7", Returns: 2}, {Text: "NOT OK", Returns: 1}},
			Count:       6,
			Returns:     3,
			TextNotKept: 2,
		},
		Unknown: domain.UnknownReasonCodes{Returns: 4, Runs: 1},
	}
}

func srRunSection(t *testing.T, figures domain.StatusReasonFigures) map[string]any {
	t.Helper()
	run := domain.RunReport{Run: domain.NamedRun(cliTestRunID), StatusReasons: figures}
	return objectAt(t, firstRun(t, decodeReportJSON(t, vwReport(run))), srReasonsKey)
}

func srItem(t *testing.T, m map[string]any, key string, i int) map[string]any {
	t.Helper()
	list := vwList(t, m, key)
	if len(list) <= i {
		t.Fatalf("%s has %d items, want at least %d", key, len(list), i+1)
	}
	return vwObj(t, list[i])
}

// srAssertFigures checks a group-figures object: its key set, count and cost.
func srAssertFigures(t *testing.T, where string, f map[string]any, invocations int, amount string, complete bool) {
	t.Helper()
	assertKeySet(t, where, sortedKeys(f), append([]string(nil), srFigureKeys...))
	if f["invocations"] != float64(invocations) {
		t.Errorf("%s.invocations = %v, want %d", where, f["invocations"], invocations)
	}
	money := objectAt(t, objectAt(t, f, "totals"), "money")
	if total := objectAt(t, money, "total"); total["state"] != "known" || total["amount"] != amount {
		t.Errorf("%s cost = %v, want known %s", where, total, amount)
	}
	if money["complete"] != complete {
		t.Errorf("%s money.complete = %v, want %v", where, money["complete"], complete)
	}
}

func TestEncodeReport_StatusReasons_SectionHasTheContractedKeysAndFlags(t *testing.T) {
	section := srRunSection(t, srFigures())

	assertKeySet(t, srReasonsKey, sortedKeys(section), append([]string(nil), srSectionKeys...))
	if section["returns"] != float64(12) {
		t.Errorf("returns = %v, want 12", section["returns"])
	}
	for _, flag := range []string{"reporters_are_not_the_source", "costs_overlap", "likely_rework_heuristic"} {
		if section[flag] != true {
			t.Errorf("%s = %v, want true", flag, section[flag])
		}
	}
}

func TestEncodeReport_StatusReasons_TreeLevelCarriesReturnsStatusAndReporters(t *testing.T) {
	level := srItem(t, srRunSection(t, srFigures()), "tree", 0)

	assertKeySet(t, "tree level", sortedKeys(level), append([]string(nil), srLevelKeys...))
	if level["code"] != "tests" || level["runs"] != float64(1) {
		t.Errorf("level = %v runs %v, want tests over 1 run", level["code"], level["runs"])
	}
	srAssertFigures(t, "returns", objectAt(t, level, "returns"), 3, "0.003", true)
	status := srItem(t, level, "by_status", 0)
	if status["kind"] != "reported" || status["code"] != "COMPLETED_NEEDS_ACTION" {
		t.Errorf("by_status = %v, want reported COMPLETED_NEEDS_ACTION", status)
	}
	srAssertFigures(t, "by_status figures", objectAt(t, status, "figures"), 3, "0.003", true)
	reporter := srItem(t, level, "reported_by", 0)
	assertKeySet(t, "reported_by item", sortedKeys(reporter), []string{"agent_type", "figures"})
	if reporter["agent_type"] != "test-reviewer" {
		t.Errorf("reported_by agent_type = %v, want test-reviewer", reporter["agent_type"])
	}
	srAssertFigures(t, "reported_by figures", objectAt(t, reporter, "figures"), 3, "0.003", true)
}

func TestEncodeReport_StatusReasons_TreeLevelCarriesModelsAndPartialReworkCost(t *testing.T) {
	level := srItem(t, srRunSection(t, srFigures()), "tree", 0)

	model := srItem(t, level, "reported_on_models", 0)
	assertKeySet(t, "model item", sortedKeys(model), []string{"model", "provider", "priced", "requests", "totals"})
	if model["model"] != "m-a" || model["provider"] != "acme" || model["priced"] != true || model["requests"] != float64(4) {
		t.Errorf("model item = %v, want priced acme m-a with 4 requests", model)
	}
	rework := objectAt(t, level, "likely_rework")
	srAssertFigures(t, "likely_rework", rework, 2, "0.007", false)
	if unpriced := vwList(t, rework, "unpriced_models"); len(unpriced) != 1 || unpriced[0] != "m-unpriced" {
		t.Errorf("likely_rework.unpriced_models = %v, want [m-unpriced]", unpriced)
	}
	if rework["missing_usage"] != float64(1) {
		t.Errorf("likely_rework.missing_usage = %v, want 1", rework["missing_usage"])
	}
}

func TestEncodeReport_StatusReasons_ChildLevelHasTheSameShapeAndEmptyLists(t *testing.T) {
	child := srItem(t, srItem(t, srRunSection(t, srFigures()), "tree", 0), "children", 0)

	assertKeySet(t, "child level", sortedKeys(child), append([]string(nil), srLevelKeys...))
	if child["code"] != "tests.false_green" {
		t.Errorf("child code = %v, want tests.false_green", child["code"])
	}
	srAssertFigures(t, "child returns", objectAt(t, child, "returns"), 2, "0.002", false)
	if got := vwList(t, child, "reported_on_models"); len(got) != 0 {
		t.Errorf("reported_on_models = %v, want an empty array", got)
	}
	if got := vwList(t, child, "children"); len(got) != 0 {
		t.Errorf("children = %v, want an empty array", got)
	}
	if status := srItem(t, child, "by_status", 0); status["kind"] != "none" {
		t.Errorf("by_status kind = %v, want none", status["kind"])
	}
	if reporter := srItem(t, child, "reported_by", 0); reporter["agent_type"] != "" {
		t.Errorf("unknown reporter agent_type = %v, want an empty string kept", reporter["agent_type"])
	}
	if rework := objectAt(t, child, "likely_rework"); rework["open"] != float64(1) {
		t.Errorf("likely_rework.open = %v, want 1", rework["open"])
	}
}

func TestEncodeReport_StatusReasons_ReturnsWithoutCodeByStatusAndAgentType(t *testing.T) {
	without := objectAt(t, srRunSection(t, srFigures()), "without_code")

	assertKeySet(t, "without_code", sortedKeys(without), []string{"figures", "by_status", "by_agent_type"})
	srAssertFigures(t, "without_code figures", objectAt(t, without, "figures"), 5, "0.005", true)
	if status := srItem(t, without, "by_status", 0); status["code"] != "SUCCESS" {
		t.Errorf("without_code.by_status = %v, want SUCCESS", status)
	}
	reporter := srItem(t, without, "by_agent_type", 0)
	assertKeySet(t, "by_agent_type item", sortedKeys(reporter), []string{"agent_type", "figures"})
	if reporter["agent_type"] != "planner" {
		t.Errorf("without_code agent_type = %v, want planner", reporter["agent_type"])
	}
}

func TestEncodeReport_StatusReasons_MalformedValuesAndUnknownReturns(t *testing.T) {
	section := srRunSection(t, srFigures())

	malformed := objectAt(t, section, "malformed")
	assertKeySet(t, "malformed", sortedKeys(malformed), []string{"values", "count", "returns", "text_not_kept"})
	if malformed["count"] != float64(6) || malformed["returns"] != float64(3) || malformed["text_not_kept"] != float64(2) {
		t.Errorf("malformed = %v, want count 6, returns 3, text_not_kept 2", malformed)
	}
	first, second := srItem(t, malformed, "values", 0), srItem(t, malformed, "values", 1)
	assertKeySet(t, "malformed value", sortedKeys(first), []string{"text", "returns"})
	if first["text"] != "7" || first["returns"] != float64(2) || second["text"] != "NOT OK" {
		t.Errorf("values = %v, %v, want 7 (2 returns) then NOT OK", first, second)
	}
	unknown := objectAt(t, section, "unknown")
	assertKeySet(t, "unknown", sortedKeys(unknown), []string{"returns", "runs"})
	if unknown["returns"] != float64(4) || unknown["runs"] != float64(1) {
		t.Errorf("unknown = %v, want 4 returns in 1 run", unknown)
	}
}
