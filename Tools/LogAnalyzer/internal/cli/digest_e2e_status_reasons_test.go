package cli_test

// End to end: the reason output of a log source, of its exported digest, and of
// a source mixing that digest with a digest written before codes were kept.
//
// Fixture testdata/statusreasons/logs, two runs:
//   - first: test-writer#1 SUCCESS without a code; implementer#1 BLOCKED with
//     no response (unknown); test-reviewer#1 COMPLETED_NEEDS_ACTION with
//     tests.false_green and the badly formatted value 7; test-writer#2 (likely
//     rework, on an unpriced model) SUCCESS without a code.
//   - second: planner#1 with only the badly formatted value "NOT OK";
//     test-reviewer#1 with tests.false_green and design.unclear.
// testdata/statusreasons/older.digest.json holds one run of two returns with no
// code keys.

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const (
	srFirstRun  = "20261102T090000Z-b001"
	srSecondRun = "20261102T100000Z-b002"
	srOlderRun  = "20261019T080000Z-0b0d"
	srFixture   = "../../testdata/statusreasons"
)

func srLogsPath() string { return filepath.Join(srFixture, "logs") }

// srRun returns one named run of a report.
func srRun(t *testing.T, report map[string]any, id string) map[string]any {
	t.Helper()
	run := e2eRunsOf(report)[id]
	if run == nil {
		t.Fatalf("report has no run %s", id)
	}
	return run
}

func srAcrossSection(t *testing.T, report map[string]any) map[string]any {
	t.Helper()
	return objectAt(t, objectAt(t, report, "across_runs"), srReasonsKey)
}

// srReturnsOf returns the status_reason_codes of every dispatch and timeline
// entry of a run, keyed by place and actor.
func srReturnsOf(t *testing.T, run map[string]any) map[string]any {
	t.Helper()
	out := map[string]any{}
	add := func(place string, item any) {
		o := vwObj(t, item)
		out[place+" "+o["actor"].(string)] = o[srCodesKey]
	}
	for _, g := range vwList(t, run, "by_agent_type") {
		for _, d := range vwList(t, vwObj(t, g), "dispatches") {
			add("dispatch", d)
		}
	}
	for _, e := range vwList(t, objectAt(t, run, "timeline"), "entries") {
		add("entry", e)
	}
	return out
}

// srLevel returns the tree level with the given code.
func srLevel(t *testing.T, levels []any, code string) map[string]any {
	t.Helper()
	for _, l := range levels {
		if level := vwObj(t, l); level["code"] == code {
			return level
		}
	}
	t.Fatalf("no level %s in %v", code, levels)
	return nil
}

// srCounts collects the headline counts of a status_reasons section.
func srCounts(t *testing.T, section map[string]any) map[string]any {
	t.Helper()
	malformed := objectAt(t, section, "malformed")
	unknown := objectAt(t, section, "unknown")
	return map[string]any{
		"returns":           section["returns"],
		"without_code":      objectAt(t, objectAt(t, section, "without_code"), "figures")["invocations"],
		"malformed_count":   malformed["count"],
		"malformed_returns": malformed["returns"],
		"unknown_returns":   unknown["returns"],
		"unknown_runs":      unknown["runs"],
	}
}

func srWantCounts(returns, without, malformed, malformedReturns, unknown, unknownRuns float64) map[string]any {
	return map[string]any{
		"returns": returns, "without_code": without, "malformed_count": malformed,
		"malformed_returns": malformedReturns, "unknown_returns": unknown, "unknown_runs": unknownRuns,
	}
}

func srAssertCounts(t *testing.T, where string, section, want map[string]any) {
	t.Helper()
	if got := srCounts(t, section); !reflect.DeepEqual(got, want) {
		t.Errorf("%s counts = %v, want %v", where, got, want)
	}
}

// srDropTextOnly removes what a digest may give differently: the text of badly
// formatted values.
func srDropTextOnly(t *testing.T, section map[string]any) map[string]any {
	t.Helper()
	malformed := objectAt(t, section, "malformed")
	delete(malformed, "values")
	delete(malformed, "text_not_kept")
	return section
}

func TestStatusReasonsFromLogs_RunFiguresAndReturnCodes(t *testing.T) {
	report := e2eReport(t, srLogsPath())
	run := srRun(t, report, srFirstRun)

	section := objectAt(t, run, srReasonsKey)
	srAssertCounts(t, "first run", section, srWantCounts(4, 2, 1, 1, 1, 1))
	tests := srLevel(t, vwList(t, section, "tree"), "tests")
	srLevel(t, vwList(t, tests, "children"), "tests.false_green")
	rework := objectAt(t, tests, "likely_rework")
	if rework["invocations"] != float64(1) || objectAt(t, objectAt(t, rework, "totals"), "money")["complete"] != false {
		t.Errorf("likely_rework = %v, want the 1 unpriced rework dispatch with partial money", rework)
	}
	codes := srReturnsOf(t, run)
	want := srWantCodes(true, []any{"tests.false_green"}, []any{"7"}, 1)
	for _, key := range []string{"dispatch test-reviewer#1", "entry test-reviewer#1"} {
		if !reflect.DeepEqual(codes[key], want) {
			t.Errorf("%s = %v, want %v", key, codes[key], want)
		}
	}
	if unknown := srWantCodes(false, nil, nil, 0); !reflect.DeepEqual(codes["entry implementer#1"], unknown) {
		t.Errorf("entry implementer#1 = %v, want unknown", codes["entry implementer#1"])
	}
}

func TestStatusReasonsFromLogs_AcrossRunsSumsTheNamedRuns(t *testing.T) {
	section := srAcrossSection(t, e2eReport(t, srLogsPath()))

	srAssertCounts(t, "across runs", section, srWantCounts(6, 2, 2, 2, 1, 1))
	levels := vwList(t, section, "tree")
	tests := srLevel(t, levels, "tests")
	if tests["runs"] != float64(2) || objectAt(t, tests, "returns")["invocations"] != float64(2) {
		t.Errorf("tests level = %v, want 2 returns over 2 runs", tests)
	}
	if design := srLevel(t, levels, "design"); design["runs"] != float64(1) {
		t.Errorf("design level runs = %v, want 1", design["runs"])
	}
}

func TestStatusReasonsRoundTrip_DigestGivesTheSameFiguresExceptBadValueText(t *testing.T) {
	logReport := e2eReport(t, srLogsPath())
	digestReport := e2eReport(t, e2eExport(t, srLogsPath(), ""))

	for _, id := range []string{srFirstRun, srSecondRun} {
		want := srDropTextOnly(t, objectAt(t, srRun(t, logReport, id), srReasonsKey))
		got := objectAt(t, srRun(t, digestReport, id), srReasonsKey)
		malformed := objectAt(t, got, "malformed")
		if len(vwList(t, malformed, "values")) != 0 || malformed["text_not_kept"] != float64(1) {
			t.Errorf("run %s digest malformed = %v, want no texts and 1 text not kept", id, malformed)
		}
		if d := e2eFirstDiff(id, want, srDropTextOnly(t, got)); d != "" {
			t.Errorf("digest figures differ from log figures at %s", d)
		}
	}
	want := srDropTextOnly(t, srAcrossSection(t, logReport))
	got := srDropTextOnly(t, srAcrossSection(t, digestReport))
	if d := e2eFirstDiff("across_runs", want, got); d != "" {
		t.Errorf("digest figures differ from log figures at %s", d)
	}
}

func TestStatusReasonsRoundTrip_DigestGivesTheSameReturnCodesExceptBadValueText(t *testing.T) {
	logReport := e2eReport(t, srLogsPath())
	digestReport := e2eReport(t, e2eExport(t, srLogsPath(), ""))

	for _, id := range []string{srFirstRun, srSecondRun} {
		want := srReturnsOf(t, srRun(t, logReport, id))
		for _, codes := range want {
			vwObj(t, codes)["malformed"] = []any{}
		}
		got := srReturnsOf(t, srRun(t, digestReport, id))
		if d := e2eFirstDiff(id, want, got); d != "" {
			t.Errorf("digest return codes differ from log return codes at %s", d)
		}
	}
}

// srMixedSource returns a directory holding a digest of the fixture logs and
// the older digest.
func srMixedSource(t *testing.T) string {
	t.Helper()
	exported := e2eExport(t, srLogsPath(), "")
	dir := t.TempDir()
	sources := map[string]string{
		"new.digest.json":   exported,
		"older.digest.json": filepath.Join(srFixture, "older.digest.json"),
	}
	for name, from := range sources {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(e2eReadFile(t, from)), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestStatusReasonsMixedSources_StateTheUnknownReturnsAndRuns(t *testing.T) {
	report := e2eReport(t, srMixedSource(t))

	older := objectAt(t, srRun(t, report, srOlderRun), srReasonsKey)
	srAssertCounts(t, "older run", older, srWantCounts(2, 0, 0, 0, 2, 1))
	srAssertCounts(t, "across runs", srAcrossSection(t, report), srWantCounts(8, 2, 2, 2, 3, 2))
	for key, codes := range srReturnsOf(t, srRun(t, report, srOlderRun)) {
		if want := srWantCodes(false, nil, nil, 0); !reflect.DeepEqual(codes, want) {
			t.Errorf("older %s = %v, want unknown", key, codes)
		}
	}
}
