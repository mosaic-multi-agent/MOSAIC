package analysis_test

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// srMixedStatuses has returns of several statuses and agent types under "a".
func srMixedStatuses() []srDispatch {
	return []srDispatch{
		srCoded("w#1", "writer", "", 1, "a.x"),
		srCoded("w#2", "writer", "BLOCKED", 2, "a.x", "a.y"),
		srCoded("z#1", "", "SOMETHING_ELSE", 4, "a.y"),
		srCoded("r#1", "reviewer", "SUCCESS", 8, "a.x"),
		srCoded("r#2", "reviewer", "BLOCKED", 16, "a.y"),
	}
}

func TestStatusReasonDetail_StatusSplitFollowsStatusOrderAndSumsToReturns(t *testing.T) {
	f := srFigures(t, srMixedStatuses()...)

	want := []srStatusRow{
		{domain.StatusReported, "SUCCESS", 1},
		{domain.StatusReported, "BLOCKED", 2},
		{domain.StatusReported, "SOMETHING_ELSE", 1},
		{domain.StatusNone, "", 1},
	}
	if got := srStatusRows(srLevel(t, f, "a").ByStatus); !reflect.DeepEqual(got, want) {
		t.Errorf("status split of a = %v, want %v", got, want)
	}
	for _, code := range []string{"a", "a.x", "a.y"} {
		level := srLevel(t, f, code)
		sum := 0
		for _, g := range level.ByStatus {
			sum += g.Figures.Invocations
		}
		if sum != level.Returns.Invocations || sum == 0 {
			t.Errorf("%s: status split sums to %d, returns = %d", code, sum, level.Returns.Invocations)
		}
	}
}

func TestStatusReasonDetail_StatusGroupsCarryTheCostOfTheirReturns(t *testing.T) {
	f := srFigures(t, srMixedStatuses()...)

	groups := srLevel(t, f, "a").ByStatus
	if len(groups) != 4 {
		t.Fatalf("status groups = %d, want 4", len(groups))
	}
	rwAssertGroup(t, "BLOCKED", groups[1].Figures, 2, (2+16)*3000)
}

func TestStatusReasonDetail_AgentTypesAscendingWithUnknownLast(t *testing.T) {
	level := srLevel(t, srFigures(t, srMixedStatuses()...), "a")

	want := []srTypeRow{{"reviewer", 2}, {"writer", 2}, {"", 1}}
	if got := srTypeRows(level.ByAgentType); !reflect.DeepEqual(got, want) {
		t.Fatalf("agent types of a = %v, want %v", got, want)
	}
	rwAssertGroup(t, "reviewer", level.ByAgentType[0].Figures, 2, (8+16)*3000)
	rwAssertGroup(t, "writer", level.ByAgentType[1].Figures, 2, (1+2)*3000)
}

func TestStatusReasonDetail_AgentTypesOfAChildHoldOnlyItsReturns(t *testing.T) {
	level := srLevel(t, srFigures(t, srMixedStatuses()...), "a.y")

	want := []srTypeRow{{"reviewer", 1}, {"writer", 1}, {"", 1}}
	if got := srTypeRows(level.ByAgentType); !reflect.DeepEqual(got, want) {
		t.Fatalf("agent types of a.y = %v, want %v", got, want)
	}
	rwAssertGroup(t, "reviewer", level.ByAgentType[0].Figures, 1, 16*3000)
}

// srModelReturns use several models, a second provider, a request without a
// model, cache writes of an assumed tier and markers of missing usage.
func srModelReturns() []srDispatch {
	cacheWrite := ctxCall("rec-cw", 0, 5, 0, 7, 1)
	return []srDispatch{
		srUsing(srCoded("w#1", "writer", "BLOCKED", 0, "a.x"),
			srCall("rec-1", "", ctxModel, 100),
			srCall("rec-2", "", rwUnpricedModel, 10),
			srCall("rec-3", "", "", 3)),
		srUsing(srCoded("w#2", "writer", "BLOCKED", 0, "a.x", "a.y"),
			srCall("rec-4", "", ctxModel, 20),
			srCall("rec-5", "prov-z", ctxModel, 30),
			cacheWrite),
		srUsing(srCoded("w#3", "writer", "BLOCKED", 0, "a.x"), srNoUsage(ctxModel), srNoUsage("")),
	}
}

func TestStatusReasonDetail_ModelsAgreeWithTheModelGroupingOfTheSameInvocations(t *testing.T) {
	alone := srPrice(t, srModelReturns()...).Overview.ByModel
	others := append(srModelReturns(),
		srCoded("o#1", "writer", "BLOCKED", 5000, "b.other"),
		srCoded("o#2", "writer", "SUCCESS", 7000),
		srOpen("o#3", "writer", 9000))

	level := srLevel(t, srFigures(t, others...), "a")

	if !reflect.DeepEqual(level.ByModel, alone) {
		t.Errorf("models of a = %+v, want %+v", level.ByModel, alone)
	}
}

func TestStatusReasonDetail_ModelsAreAttributedPerRequest(t *testing.T) {
	level := srLevel(t, srFigures(t, srModelReturns()...), "a")

	type row struct {
		provider domain.ProviderID
		model    domain.ModelID
		requests int
	}
	var got []row
	for _, m := range level.ByModel {
		got = append(got, row{m.Provider, m.Model, m.Requests})
	}
	want := []row{
		{"", ctxModel, 3},
		{"prov-z", ctxModel, 1},
		{"", rwUnpricedModel, 1},
		{"", "", 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("model rows = %v, want %v", got, want)
	}
}

func TestStatusReasonDetail_ModelRowsOfAChildHoldOnlyItsRequests(t *testing.T) {
	f := srFigures(t,
		srUsing(srCoded("w#1", "writer", "BLOCKED", 0, "a.x"), srCall("rec-1", "", ctxModel, 100)),
		srUsing(srCoded("w#2", "writer", "BLOCKED", 0, "a.y"), srCall("rec-2", "", rwUnpricedModel, 10)),
	)

	rows := srLevel(t, f, "a.x").ByModel
	if len(rows) != 1 || rows[0].Model != ctxModel || rows[0].Requests != 1 {
		t.Fatalf("model rows of a.x = %+v, want one request of %s", rows, ctxModel)
	}
	assertMoneyKnown(t, "a.x model cost", rows[0].Totals.Money.Total, 100*3000)
}

func TestStatusReasonDetail_ReturnWithoutUsageIsInNoModelRow(t *testing.T) {
	f := srFigures(t,
		srUsing(srCoded("w#1", "writer", "BLOCKED", 0, "a.x")),
		srUsing(srCoded("w#2", "writer", "BLOCKED", 0, "a.x"), srNoUsage(ctxModel)),
		srUsing(srCoded("w#3", "writer", "BLOCKED", 0, "a.x"), srNoUsage("")),
	)

	level := srLevel(t, f, "a.x")
	if level.Returns.Invocations != 3 {
		t.Errorf("returns = %d, want 3", level.Returns.Invocations)
	}
	if level.Returns.MissingUsage != 3 {
		t.Errorf("missing usage = %d, want 3", level.Returns.MissingUsage)
	}
	if len(level.ByModel) != 0 {
		t.Errorf("model rows = %+v, want none", level.ByModel)
	}
}
