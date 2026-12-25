package report

import (
	"fmt"
	"slices"
	"strings"
)

// progress is how far a suite got and what it ran on.
type progress struct {
	tests    []TestReport
	partial  bool
	done     int
	planned  int
	versions []string
}

// suiteProgress derives the done and planned repetitions and the harness
// versions of tests. It returns a copy of tests carrying each test's done count.
// A repetition is done when it has a run, also when the run was excluded. An
// unknown planned count (0) never makes a suite partial, and it leaves the
// suite's planned count unknown.
func suiteProgress(tests []TestReport) progress {
	out := progress{tests: slices.Clone(tests)}
	planUnknown := false
	for i := range out.tests {
		t := &out.tests[i]
		t.DoneRepetitions = len(t.Runs)
		out.done += t.DoneRepetitions
		out.planned += t.PlannedRepetitions
		if t.PlannedRepetitions == 0 {
			planUnknown = true
		} else if t.DoneRepetitions < t.PlannedRepetitions {
			out.partial = true
		}
		for _, run := range t.Runs {
			if run.HarnessVersion != "" && !slices.Contains(out.versions, run.HarnessVersion) {
				out.versions = append(out.versions, run.HarnessVersion)
			}
		}
	}
	if planUnknown {
		out.planned = 0
	}
	return out
}

// partialMark is the first line of the text report of an unfinished suite.
func partialMark(r Result) string {
	if r.PlannedRepetitions == 0 {
		return fmt.Sprintf("PARTIAL REPORT: %d repetitions done, planned count unknown", r.DoneRepetitions)
	}
	return fmt.Sprintf("PARTIAL REPORT: %d of %d repetitions done", r.DoneRepetitions, r.PlannedRepetitions)
}

// harnessVersionsLine is the text report's one line about harness versions.
func harnessVersionsLine(versions []string) string {
	if len(versions) == 0 {
		return "Harness versions: unknown"
	}
	return "Harness versions: " + strings.Join(versions, ", ")
}

// repetitionProgress is a test line's done/planned note. A test with an unknown
// planned count names its done count in a partial report and nothing otherwise.
func repetitionProgress(t TestReport, partial bool) string {
	switch {
	case t.PlannedRepetitions > 0:
		return fmt.Sprintf(", repetitions done %d/%d", t.DoneRepetitions, t.PlannedRepetitions)
	case partial:
		return fmt.Sprintf(", repetitions done %d", t.DoneRepetitions)
	default:
		return ""
	}
}
