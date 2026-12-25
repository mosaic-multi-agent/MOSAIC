package report_test

import (
	"reflect"
	"testing"
)

func TestRenderJSON_UnfinishedSuite_CarriesPartialMarkAndCounts(t *testing.T) {
	decoded := jsonReport(t, buildReport(
		plannedTest("first", 3, "1.0", "1.0"),
		plannedTest("second", 4),
	))

	if decoded["partial"] != true {
		t.Errorf("partial = %v, want true", decoded["partial"])
	}
	assertNumber(t, decoded, "done_repetitions", 2)
	assertNumber(t, decoded, "planned_repetitions", 7)
	assertNumber(t, jsonTest(t, decoded, 0), "done_repetitions", 2)
	assertNumber(t, jsonTest(t, decoded, 0), "planned_repetitions", 3)
	assertNumber(t, jsonTest(t, decoded, 1), "done_repetitions", 0)
	assertNumber(t, jsonTest(t, decoded, 1), "planned_repetitions", 4)
}

func TestRenderJSON_FinishedSuite_HasCountsAndNoPartialMark(t *testing.T) {
	decoded := jsonReport(t, buildReport(plannedTest("first", 2, "1.0", "1.0")))

	assertAbsent(t, decoded, "partial")
	assertNumber(t, decoded, "done_repetitions", 2)
	assertNumber(t, decoded, "planned_repetitions", 2)
	assertNumber(t, jsonTest(t, decoded, 0), "done_repetitions", 2)
	assertNumber(t, jsonTest(t, decoded, 0), "planned_repetitions", 2)
}

func TestRenderJSON_UnknownPlannedCount_OmitsPlannedRepetitions(t *testing.T) {
	decoded := jsonReport(t, buildReport(plannedTest("first", 0, "1.0")))

	assertAbsent(t, decoded, "planned_repetitions")
	assertAbsent(t, jsonTest(t, decoded, 0), "planned_repetitions")
	assertNumber(t, decoded, "done_repetitions", 1)
	assertNumber(t, jsonTest(t, decoded, 0), "done_repetitions", 1)
}

func TestRenderJSON_SeveralHarnessVersions_AreListed(t *testing.T) {
	decoded := jsonReport(t, buildReport(plannedTest("first", 2, "2.1.0", "2.2.0")))

	want := []any{"2.1.0", "2.2.0"}
	if !reflect.DeepEqual(decoded["harness_versions"], want) {
		t.Errorf("harness_versions = %v, want %v", decoded["harness_versions"], want)
	}
}

func TestRenderJSON_UnknownVersionsAndNoSavedSuite_OmitsBothFields(t *testing.T) {
	decoded := jsonReport(t, buildReport(plannedTest("first", 2, "", "")))

	assertAbsent(t, decoded, "harness_versions")
	assertAbsent(t, decoded, "saved_suite_id")
}

func TestRenderJSON_SavedSuiteID_TellsReportsOfTheSameSavedSuiteApart(t *testing.T) {
	earlier := buildReport(plannedTest("first", 2, "1.0"))
	earlier.SavedSuiteID = "saved-a"
	later := buildReport(plannedTest("first", 2, "1.0", "1.1"))
	later.SavedSuiteID = "saved-a"
	other := buildReport(plannedTest("first", 2, "1.0"))
	other.SavedSuiteID = "saved-b"

	for _, c := range []struct {
		name string
		got  any
		want string
	}{
		{"earlier report", jsonReport(t, earlier)["saved_suite_id"], "saved-a"},
		{"later report of the same suite", jsonReport(t, later)["saved_suite_id"], "saved-a"},
		{"report of another suite", jsonReport(t, other)["saved_suite_id"], "saved-b"},
	} {
		if c.got != c.want {
			t.Errorf("%s: saved_suite_id = %v, want %q", c.name, c.got, c.want)
		}
	}
}
