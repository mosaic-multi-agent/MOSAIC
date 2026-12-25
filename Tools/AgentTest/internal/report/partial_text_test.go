package report_test

import (
	"regexp"
	"strings"
	"testing"

	"mosaic-agent-test/internal/report"
)

func textReport(t *testing.T, r report.Result) string {
	t.Helper()
	out, err := renderText(t, r)
	if err != nil {
		t.Fatalf("RenderText: %v", err)
	}
	return out
}

// testBlock returns the lines that belong to the test called name: its own
// line and the indented lines that follow.
func testBlock(t *testing.T, out, name string) string {
	t.Helper()
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, name+":") {
			continue
		}
		block := []string{line}
		for _, next := range lines[i+1:] {
			if !strings.HasPrefix(next, " ") {
				break
			}
			block = append(block, next)
		}
		return strings.Join(block, "\n")
	}
	t.Fatalf("no line for test %q:\n%s", name, out)
	return ""
}

// harnessVersionLines returns the suite's lines about harness versions. The
// lines of single runs are indented and not among them.
func harnessVersionLines(out string) []string {
	var found []string
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, " ") && strings.Contains(strings.ToLower(line), "harness version") {
			found = append(found, line)
		}
	}
	return found
}

func TestRenderText_UnfinishedSuite_StartsWithPartialMarkAndCounts(t *testing.T) {
	out := textReport(t, buildReport(
		plannedTest("first", 5, "1.0", "1.0", "1.0"),
		plannedTest("second", 9),
	))

	first, _, _ := strings.Cut(out, "\n")
	if !strings.Contains(first, "PARTIAL REPORT") {
		t.Fatalf("first line = %q, want it to contain %q", first, "PARTIAL REPORT")
	}
	for _, number := range []string{"3", "14"} {
		if !regexp.MustCompile(`\b` + number + `\b`).MatchString(first) {
			t.Errorf("first line = %q, want the done (3) and planned (14) repetitions", first)
		}
	}
}

// The mark comes first even when the report also has failures to announce.
func TestRenderText_UnfinishedSuiteWithFailure_StartsWithPartialMark(t *testing.T) {
	failing := plannedTest("first", 5, "1.0")
	failing.Runs[0] = mismatchingRun("first", 1)
	r := buildReport(failing)
	if len(r.FailureStatements()) == 0 {
		t.Fatal("fixture produces no failure statement")
	}

	out := textReport(t, r)

	first, _, _ := strings.Cut(out, "\n")
	if !strings.Contains(first, "PARTIAL REPORT") {
		t.Errorf("first line = %q, want it to contain %q", first, "PARTIAL REPORT")
	}
}

func TestRenderText_UnknownPlannedCount_ShowsNoZeroPlanned(t *testing.T) {
	out := textReport(t, buildReport(plannedTest("first", 0, "1.0")))

	if strings.Contains(out, "1/0") {
		t.Errorf("unknown planned count is shown as zero:\n%s", out)
	}
}

func TestRenderText_UnfinishedSuite_ShowsDoneAndPlannedPerTest(t *testing.T) {
	out := textReport(t, buildReport(
		plannedTest("first", 5, "1.0", "1.0", "1.0"),
		plannedTest("second", 9),
	))

	for name, want := range map[string]string{"first": "3/5", "second": "0/9"} {
		if block := testBlock(t, out, name); !strings.Contains(block, want) {
			t.Errorf("test %q does not show %q:\n%s", name, want, block)
		}
	}
}

func TestRenderText_FinishedSuite_IsNotMarkedPartial(t *testing.T) {
	out := textReport(t, buildReport(plannedTest("first", 2, "1.0", "1.0")))

	if strings.Contains(out, "PARTIAL REPORT") {
		t.Errorf("finished suite is marked partial:\n%s", out)
	}
}

func TestRenderText_HarnessVersions_AreOneLine(t *testing.T) {
	cases := []struct {
		name     string
		versions []string
		want     []string
	}{
		{"one", []string{"2.1.0", "2.1.0"}, []string{"2.1.0"}},
		{"several", []string{"2.1.0", "2.2.0"}, []string{"2.1.0", "2.2.0"}},
		{"unknown", []string{"", ""}, []string{"unknown"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := textReport(t, buildReport(plannedTest("first", 2, c.versions...)))

			lines := harnessVersionLines(out)
			if len(lines) != 1 {
				t.Fatalf("suite harness version lines = %q, want exactly one:\n%s", lines, out)
			}
			for _, want := range c.want {
				if strings.Count(lines[0], want) != 1 {
					t.Errorf("line %q, want it to name %q once", lines[0], want)
				}
			}
		})
	}
}

func TestRender_ReportWithoutRuns_IsWellFormed(t *testing.T) {
	r := buildReport(plannedTest("first", 2), plannedTest("second", 3))

	out := textReport(t, r)
	decoded := jsonReport(t, r)

	if !strings.Contains(out, "PARTIAL REPORT") {
		t.Errorf("text report without runs is not marked partial:\n%s", out)
	}
	if decoded["partial"] != true {
		t.Errorf("partial = %v, want true", decoded["partial"])
	}
	for i := range 2 {
		if runs, ok := jsonTest(t, decoded, i)["runs"].([]any); !ok || len(runs) != 0 {
			t.Errorf("runs of test %d = %v, want an empty list", i, jsonTest(t, decoded, i)["runs"])
		}
	}
}
