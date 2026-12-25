package resultstore

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Condition kinds and termination reasons of runs that claim no model result,
// as written in report JSON.
var (
	unclaimedConditions   = []string{"run_not_started", "subject_never_started", "infrastructure_fault"}
	unclaimedTerminations = []string{"spawn_failed", "infrastructure_stop"}
)

// observedModel returns the subject model a run is filed and labelled under:
// the first non-blank observed model, or "" when the run has none.
func observedModel(run RunReportWire) string {
	for _, m := range run.ObservedSubjectModels {
		if strings.TrimSpace(m) != "" {
			return m
		}
	}
	return ""
}

// hasObservedModel reports whether the run recorded observed models and none
// of the entries is blank.
func hasObservedModel(run RunReportWire) bool {
	return len(run.ObservedSubjectModels) > 0 &&
		!slices.ContainsFunc(run.ObservedSubjectModels, func(m string) bool { return strings.TrimSpace(m) == "" })
}

// isVerifiedRun reports whether every observed model of the run is the
// selected one.
func isVerifiedRun(run RunReportWire) bool {
	return hasObservedModel(run) &&
		!slices.ContainsFunc(run.ObservedSubjectModels, func(m string) bool { return m != run.SubjectModel })
}

// claimsModelResult reports whether the run says something about the model.
// A run that did not start, or that the tool itself broke, does not. Older
// reports may lack either field; the other one then decides.
func claimsModelResult(run RunReportWire) bool {
	if slices.Contains(unclaimedTerminations, run.TerminationReason) {
		return false
	}
	return !slices.ContainsFunc(run.Conditions, func(c ConditionWire) bool {
		return slices.Contains(unclaimedConditions, c.Kind)
	})
}

// unverifiedModelReason checks every run of every test and returns a
// human-readable reason when the report cannot be attributed to its selected
// model. It returns "" when the report is acceptable.
func unverifiedModelReason(wire ReportWire) string {
	verified := false
	for _, test := range wire.Tests {
		for i, run := range test.Runs {
			where := fmt.Sprintf("test %q run %d", test.TestName, i+1)
			for _, m := range run.ObservedSubjectModels {
				if strings.TrimSpace(m) != "" && m != run.SubjectModel {
					return fmt.Sprintf("%s: observed subject model %q differs from selected model %q",
						where, m, run.SubjectModel)
				}
			}
			if !hasObservedModel(run) && claimsModelResult(run) {
				return where + ": no observed subject model recorded"
			}
			verified = verified || isVerifiedRun(run)
		}
	}
	if !verified {
		return "no run has a verified subject model"
	}
	return ""
}

// partialReason returns why a report of an unfinished suite is refused, or ""
// when data is not such a report. It looks at nothing else, so that a partial
// report without runs is refused for being partial.
func partialReason(data []byte) string {
	var head struct {
		SchemaVersion string `json:"schema_version"`
		Partial       bool   `json:"partial"`
		Done          int    `json:"done_repetitions"`
		Planned       int    `json:"planned_repetitions"`
	}
	if err := json.Unmarshal(data, &head); err != nil || head.SchemaVersion == "" || !head.Partial {
		return ""
	}
	if head.Planned == 0 {
		return fmt.Sprintf("report is partial: the suite is unfinished, %d repetitions done", head.Done)
	}
	return fmt.Sprintf("report is partial: the suite is unfinished, %d of %d repetitions done",
		head.Done, head.Planned)
}
