package report_test

// Fixtures for the failure kind tests: runs that did not start, hit a tool
// error or have an unverified model, assembled the way the suite records them.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/report"
)

const (
	startCause      = "runner/deploy error before subject started: cannot write C:/sandbox/folder-a/agent.md"
	refusalCause    = "Authentication error: not logged in."
	toolFaultCause  = "the test tool failed during the run: decoding the envelope failed"
	noUsageDetail   = "no subject usage in the logs"
	orphanDetail    = "usage belongs to no run"
	mismatchDetail  = "selected subject model model-selected-a, observed model-observed-b"
	notStartedLine1 = "RUNS NOT STARTED: 1 run(s) did not start"
	toolErrorLine1  = "TOOL ERROR: 1 run(s) hit a tool/infrastructure error"
)

// failOnPanic turns a panic of the code under test into a test failure, so one
// failing case does not stop the whole test binary.
func failOnPanic(t *testing.T) {
	t.Helper()
	if rec := recover(); rec != nil {
		t.Fatalf("code under test panicked: %v", rec)
	}
}

func baseRun(testName string, number int) report.RunReport {
	return report.RunReport{
		Key:          domain.RunKey{RunID: "run-001", TestName: testName, RunNumber: number},
		Verdict:      domain.VerdictFail,
		Reasons:      []domain.FailureReason{domain.ReasonInfrastructure},
		SubjectModel: selectedModel,
	}
}

func withCondition(run report.RunReport, kind domain.RunConditionKind, detail string) report.RunReport {
	run.Conditions = append(run.Conditions, domain.RunCondition{Kind: kind, Detail: detail})
	return run
}

// withoutEvidence marks run as evaluated with no model evidence.
func withoutEvidence(run report.RunReport, reason domain.NoEvidenceReason, detail string) report.RunReport {
	run.ModelValidity = domain.ModelNoEvidence
	run.ModelNoEvidenceReason = reason
	run.ModelValidityDetail = detail
	run.Reasons = append(run.Reasons, domain.ReasonModelUnverified)
	return run
}

// notStartedRun is a run the runner never launched.
func notStartedRun(testName string, number int, cause string) report.RunReport {
	return withCondition(baseRun(testName, number), domain.ConditionRunNotStarted, cause)
}

// refusedRun is a run whose harness process was launched and refused to run.
func refusedRun(testName string, number int, cause string) report.RunReport {
	run := withCondition(baseRun(testName, number), domain.ConditionSubjectNeverStarted, cause)
	run.TerminationReason = string(domain.DispositionSpawnFailed)
	return withoutEvidence(run, domain.NoEvidenceNoSubjectUsage, noUsageDetail)
}

// faultedRun is a launched run in which the test tool recorded a fault.
func faultedRun(testName string, number int, cause string) report.RunReport {
	run := withCondition(baseRun(testName, number), domain.ConditionInfrastructureFault, cause)
	return withoutEvidence(run, domain.NoEvidenceNoData, noUsageDetail)
}

// mismatchingRun is a run whose logs show another model than the selected one.
func mismatchingRun(testName string, number int) report.RunReport {
	run := baseRun(testName, number)
	run.ModelValidity = domain.ModelMismatch
	run.ModelValidityDetail = mismatchDetail
	run.ObservedSubjectModels = []string{observedOther}
	run.Reasons = []domain.FailureReason{domain.ReasonInfrastructure, domain.ReasonModelUnverified}
	return run
}

// excludedTest is an infrastructure-failed test whose runs are all excluded for
// reason, with a detail naming the missing model evidence.
func excludedTest(name string, reason domain.ExclusionReason, detail string, runs ...report.RunReport) report.TestReport {
	exclusions := make([]domain.ExcludedRun, 0, len(runs))
	for _, run := range runs {
		exclusions = append(exclusions, domain.ExcludedRun{
			Key: run.Key, Reason: reason, Detail: detail, TerminationReason: run.TerminationReason,
		})
	}
	return report.TestReport{
		TestName: name,
		Layer:    domain.LayerSubagent,
		Aggregate: domain.AggregateResult{
			TestName: name, Verdict: domain.VerdictFail,
			Reasons:               []domain.FailureReason{domain.ReasonInfrastructure},
			Excluded:              len(runs),
			InfrastructureFailure: true,
			TotalCost:             domain.CostReport{Attribution: domain.AttributionAttributed},
			Exclusions:            exclusions,
		},
		Runs: runs,
	}
}

// failedTest is excludedTest with the exclusion a run without model evidence gets.
func failedTest(name string, runs ...report.RunReport) report.TestReport {
	return excludedTest(name, domain.ExclusionModelEvidenceMissing, noUsageDetail, runs...)
}

func buildSuite(id string, tests ...report.TestReport) report.Result {
	return report.Build(id, fixtureStarted(), fixtureFinished(), tests, "")
}
