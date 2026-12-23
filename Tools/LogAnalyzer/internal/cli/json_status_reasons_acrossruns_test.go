package cli_test

// Tests for the reason figures across runs and on the unattributable bucket in
// the report JSON (EncodeReport), for a report without any returns, and for
// the total JSON staying unchanged.

import (
	"bytes"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/cli"
	"mosaic-log-analyzer/internal/domain"
)

// srAssertEmptySection checks a status_reasons object of no returns: every list
// is an empty array and every count is zero.
func srAssertEmptySection(t *testing.T, section map[string]any) {
	t.Helper()
	assertKeySet(t, srReasonsKey, sortedKeys(section), append([]string(nil), srSectionKeys...))
	without := objectAt(t, section, "without_code")
	malformed := objectAt(t, section, "malformed")
	unknown := objectAt(t, section, "unknown")
	lists := map[string][]any{
		"tree":                       vwList(t, section, "tree"),
		"without_code.by_status":     vwList(t, without, "by_status"),
		"without_code.by_agent_type": vwList(t, without, "by_agent_type"),
		"malformed.values":           vwList(t, malformed, "values"),
	}
	for name, list := range lists {
		if len(list) != 0 {
			t.Errorf("%s = %v, want an empty array", name, list)
		}
	}
	figures := objectAt(t, without, "figures")
	if got := vwList(t, figures, "unpriced_models"); len(got) != 0 {
		t.Errorf("without_code unpriced_models = %v, want an empty array", got)
	}
	counts := map[string]any{
		"returns": section["returns"], "without_code.invocations": figures["invocations"],
		"malformed.count": malformed["count"], "malformed.returns": malformed["returns"],
		"malformed.text_not_kept": malformed["text_not_kept"],
		"unknown.returns":         unknown["returns"], "unknown.runs": unknown["runs"],
	}
	for name, v := range counts {
		if v != float64(0) {
			t.Errorf("%s = %v, want 0", name, v)
		}
	}
}

func TestEncodeReport_StatusReasons_RunWithoutReturns_EncodesEmptyArraysNotNull(t *testing.T) {
	srAssertEmptySection(t, srRunSection(t, domain.StatusReasonFigures{}))
}

func TestEncodeReport_StatusReasons_AcrossRunsWithoutReturns_EncodesEmptyArraysNotNull(t *testing.T) {
	across := arAcrossJSON(t, vwReport())

	srAssertEmptySection(t, objectAt(t, across, srReasonsKey))
}

func TestEncodeReport_StatusReasons_AcrossRunsCarriesItsOwnFiguresWithRunCounts(t *testing.T) {
	figures := srFigures()
	figures.Returns = 30
	figures.Tree[0].Runs = 2
	figures.Unknown = domain.UnknownReasonCodes{Returns: 9, Runs: 2}
	report := arAcrossRunsReport()
	report.AcrossRuns.StatusReasons = figures

	section := objectAt(t, arAcrossJSON(t, report), srReasonsKey)

	assertKeySet(t, "across_runs."+srReasonsKey, sortedKeys(section), append([]string(nil), srSectionKeys...))
	if section["returns"] != float64(30) {
		t.Errorf("returns = %v, want 30", section["returns"])
	}
	level := srItem(t, section, "tree", 0)
	if level["runs"] != float64(2) {
		t.Errorf("tree level runs = %v, want 2", level["runs"])
	}
	unknown := objectAt(t, section, "unknown")
	if unknown["returns"] != float64(9) || unknown["runs"] != float64(2) {
		t.Errorf("unknown = %v, want 9 returns in 2 runs", unknown)
	}
}

func TestEncodeReport_StatusReasons_AcrossRunsHasTheShapeOfARun(t *testing.T) {
	report := arAcrossRunsReport()
	report.AcrossRuns.StatusReasons = srFigures()

	section := objectAt(t, arAcrossJSON(t, report), srReasonsKey)

	if want := srRunSection(t, srFigures()); !reflect.DeepEqual(section, want) {
		t.Errorf("across_runs section = %v, want the same encoding as a run: %v", section, want)
	}
}

func TestEncodeReport_StatusReasons_UnattributableRunCarriesItsOwnFigures(t *testing.T) {
	report := vwReport()
	report.Unattributable = &domain.RunReport{Run: domain.UnattributableRun(), StatusReasons: srFigures()}

	section := objectAt(t, objectAt(t, decodeReportJSON(t, report), "unattributable"), srReasonsKey)

	if section["returns"] != float64(12) || len(vwList(t, section, "tree")) != 1 {
		t.Errorf("unattributable section = %v, want its 12 returns and 1 level", section)
	}
}

func TestEncodeRunTotal_RunWithStatusReasons_KeepsBytes(t *testing.T) {
	encode := func(figures domain.StatusReasonFigures) []byte {
		run := vwRun()
		run.StatusReasons = figures
		total, ok := app.RunTotalFor(vwReport(run), cliTestRunID)
		if !ok {
			t.Fatalf("RunTotalFor: run %s not found", cliTestRunID)
		}
		var buf bytes.Buffer
		if err := cli.EncodeRunTotal(&buf, total); err != nil {
			t.Fatalf("EncodeRunTotal: %v", err)
		}
		return buf.Bytes()
	}

	got, want := encode(srFigures()), encode(domain.StatusReasonFigures{})

	if !bytes.Equal(got, want) {
		t.Errorf("total output changed with reason figures:\n with %s\n without %s", got, want)
	}
}
