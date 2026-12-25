package suite

import (
	"slices"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/report"
)

// ReportTest is one test of the plan, as the report needs it.
type ReportTest struct {
	ID          string
	NumericID   int
	Description string
	Layer       domain.TestLayer
	Policy      domain.RepetitionPolicy
}

// ReportInput is what a suite report is built from.
type ReportInput struct {
	SuiteID, SavedSuiteID      string
	CatalogFolder, ToolVersion string
	StartedAt                  time.Time
	Tests                      []ReportTest // in plan order
	Repetitions                []domain.RepetitionResult
}

// BuildReport builds the report of a suite from its finished repetitions.
// Runs are listed by repetition number, whatever order they finished in. The
// report finishes with its latest repetition, or when it started if it has
// none.
func BuildReport(in ReportInput) report.Result {
	finished := time.Time{}
	tests := make([]report.TestReport, len(in.Tests))
	for i, test := range in.Tests {
		var attempts []domain.TestResult
		var runs []report.RunReport
		for _, rep := range repetitionsOf(test.ID, in.Repetitions) {
			attempts = append(attempts, rep.Attempts...)
			runs = append(runs, runReport(rep.Attempts[len(rep.Attempts)-1]))
			if rep.FinishedAt.After(finished) {
				finished = rep.FinishedAt
			}
		}
		agg := evaluate.Aggregate(attempts, test.Policy)
		numericID := agg.NumericID
		if numericID == 0 {
			numericID = test.NumericID
		}
		tests[i] = report.TestReport{
			TestName:           test.ID,
			NumericID:          numericID,
			Description:        test.Description,
			Layer:              test.Layer,
			Aggregate:          agg,
			Runs:               runs,
			PlannedRepetitions: test.Policy.Repetitions,
		}
	}
	if finished.IsZero() {
		finished = in.StartedAt
	}

	result := report.Build(in.SuiteID, in.StartedAt, finished, tests, in.CatalogFolder)
	result.ToolVersion = in.ToolVersion
	result.SavedSuiteID = in.SavedSuiteID
	return result
}

// repetitionsOf returns the repetitions of testID by number.
func repetitionsOf(testID string, all []domain.RepetitionResult) []domain.RepetitionResult {
	var out []domain.RepetitionResult
	for _, r := range all {
		if r.TestID == testID && len(r.Attempts) > 0 {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b domain.RepetitionResult) int { return a.Number - b.Number })
	return out
}

// runReport is what the report shows of a repetition's outcome.
func runReport(final domain.TestResult) report.RunReport {
	return report.RunReport{
		Key:                   final.Key,
		Verdict:               final.Verdict,
		Reasons:               final.Reasons,
		Assertions:            final.Assertions,
		Conditions:            final.Conditions,
		Duration:              final.Duration,
		Cost:                  final.Cost,
		NegativeApplied:       final.NegativeApplied,
		RetainedSandboxPath:   final.RetainedSandboxPath,
		SubjectVersion:        final.SubjectVersion,
		SubjectModel:          final.SubjectModel,
		HarnessID:             final.HarnessID,
		HarnessVersion:        final.HarnessVersion,
		TerminationReason:     final.TerminationReason,
		TestVersion:           final.Version,
		NumericID:             final.NumericID,
		ObservedSubjectModels: final.ObservedSubjectModels,
		ModelValidity:         final.ModelValidity,
		ModelValidityDetail:   final.ModelValidityDetail,
		ModelNoEvidenceReason: final.ModelNoEvidenceReason,
		Subject:               subjectFailure(final),
	}
}
