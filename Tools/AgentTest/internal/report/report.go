// Package report defines the single result model both renderings and both
// frontends consume, and the two renderings built from it.
//
// Two renderings built from two traversals of the evidence eventually
// disagree, and a test tool whose human answer and machine answer differ is
// worse than one that only has the machine answer. report.Result is the
// only model a rendering or a frontend may traverse: no consumer computes a
// count, a total or an outcome class of its own.
package report

import (
	"fmt"
	"io"
	"time"

	"mosaic-agent-test/internal/domain"
)

// SchemaVersion is the machine-readable report's version. The report may
// change as long as summary creation can still read it.
const SchemaVersion = "1"

// ReportErrorKind is a stable string identifying a report-level error type.
type ReportErrorKind string

const (
	// ErrorUnknownRunResidual means usage records in the unknown-run bucket
	// could not be attributed to any run after merging.
	ErrorUnknownRunResidual ReportErrorKind = "unknown_run_residual"
)

// ReportError is one report-level error condition.
type ReportError struct {
	// Kind identifies the error type. Machine-readable, stable string.
	Kind ReportErrorKind
	// Detail is a human-readable description.
	Detail string
	// Count is the number of affected items (e.g., residual records).
	Count int
}

// Result is the one model every rendering and every frontend derives from.
type Result struct {
	SchemaVersion string
	SuiteID       string
	StartedAt     time.Time
	FinishedAt    time.Time
	Tests         []TestReport
	Counts        map[domain.Verdict]int
	TotalCost     domain.CostReport
	// InfrastructureFailures counts the excluded runs of tests that ended as an
	// infrastructure failure, and for every other test the runs that did not
	// start or hit a tool error. It is kept separate from the verdict counts
	// because it is a statement about the tool rather than about the subject.
	InfrastructureFailures int

	// EffectiveRepetitions, when non-nil, is the repetitions count that was in
	// effect for this run — either a CLI/TUI override or the suite's authored
	// default as resolved by the caller. Nil means the caller did not record it.
	// The text renderer surfaces this in the report header so a user can
	// confirm the value without examining the suite file.
	EffectiveRepetitions *int

	// CatalogFolder is the agent catalog directory that was used for
	// this run's agent deployments. Suite-level (not per-run on
	// RunReport) because the catalog folder is process-wide and
	// constant for all runs in a single invocation. Empty means no
	// catalog folder was configured (production catalog was used).
	CatalogFolder string

	// Errors is a list of report-level error conditions that are not
	// attributable to any single test or run. Machine-readable so downstream
	// tooling can check for them without parsing per-run detail.
	// Renders as [] (never null) on the wire.
	Errors []ReportError

	// ToolVersion is the version of the mosaic-agent-test binary that produced
	// this report. Distinct from SchemaVersion (wire-format version) and per-run
	// SubjectVersion (tested agent's version). Set on the Result returned by
	// Build at the production call site in the suite, not by Build itself.
	// Empty means not recorded (e.g. pre-feature invocation or test double).
	ToolVersion string

	// ModelVerdict is MODEL_UNVERIFIED when there are no runs or a run's
	// FailureKind is model unverified, else NO_MODEL_RESULT when a run did not
	// start or hit a tool error, else MODEL_VERIFIED.
	ModelVerdict domain.ModelVerdict
	// ModelLabel is the runs' common ModelLabel() when MODEL_VERIFIED, "" otherwise.
	ModelLabel string
	// UnverifiedRuns counts the runs of kind model unverified.
	UnverifiedRuns int

	// Partial is true when a test with a known planned count has fewer done
	// repetitions.
	Partial bool
	// DoneRepetitions counts the repetitions of all tests that have a run.
	DoneRepetitions int
	// PlannedRepetitions is zero when unknown.
	PlannedRepetitions int
	// HarnessVersions holds every known version once, in the order of the
	// report's runs.
	HarnessVersions []string
	// SavedSuiteID is set by the caller of Build. Empty when the report does
	// not come from a saved suite.
	SavedSuiteID string
}

// TestReport is one test's aggregate outcome plus its per-repetition detail.
type TestReport struct {
	TestName    string // human-readable display name of the test
	NumericID   int    // Stable numeric identity, sourced from Definition.NumericID.
	Description string
	Layer       domain.TestLayer
	Aggregate   domain.AggregateResult
	Runs        []RunReport

	// DoneRepetitions is derived by Build.
	DoneRepetitions int
	// PlannedRepetitions is set by the caller of Build. Zero means unknown.
	PlannedRepetitions int
}

// RunReport is one repetition's outcome.
type RunReport struct {
	Key             domain.RunKey
	Verdict         domain.Verdict
	Reasons         []domain.FailureReason
	Assertions      []domain.AssertionResult
	Conditions      []domain.RunCondition
	Duration        time.Duration
	Cost            domain.CostReport
	NegativeApplied bool

	// RetainedSandboxPath is the sandbox left on disk for diagnosis, empty
	// when none was retained. Printed by both renderings: a retention
	// feature whose path a user has to guess is not a feature.
	RetainedSandboxPath string

	// Subject carries the subject's own failure output on a non-zero exit.
	// Zero-valued when the subject exited zero.
	Subject SubjectFailure

	// SubjectVersion is the version of the subject definition this run
	// exercised, carried from RunEvidence through TestResult. Empty means the
	// source declared no version; both renderings show it as unknown rather
	// than blank, so a reader never mistakes an absent version for a real one.
	SubjectVersion string

	// SubjectModel is the model this repetition selected,
	// carried from RunEvidence through TestResult. It is a selection, not a
	// label: the observed model (ObservedSubjectModels) labels a run. Empty
	// means none was recorded; the JSON rendering shows that as unknown.
	SubjectModel string

	// HarnessID names the harness adapter that produced this run, carried
	// from RunEvidence through TestResult. Per-run placement (not
	// report-level) because a single invocation may run different attempts
	// against different harnesses once harness selection is resolved.
	//
	// Empty means no harness identity was recorded; both renderings show
	// that as unknown, never as blank.
	HarnessID string

	// HarnessVersion is the version of the harness that ran this run,
	// carried from TestResult. Empty means unknown.
	HarnessVersion string

	// TerminationReason names why this run ended. Values match
	// domain.RunDisposition: "completed", "early_exit", "timed_out",
	// "turn_limit", "spawn_failed". Empty only when disposition was not
	// recorded, which both renderings show as "unknown" rather than blank.
	TerminationReason string

	// TestVersion is the content version of the test definition this run
	// exercised, sourced from domain.TestResult.Version and copied by the suite.
	// Zero means the value was not recorded.
	TestVersion int

	// NumericID is the stable numeric identity of the test definition this run
	// exercised, sourced from domain.TestResult.NumericID and copied by the suite.
	// Zero means the value was not recorded.
	NumericID int

	// ObservedSubjectModels are the subject model(s) the run's logs show,
	// carried from domain.TestResult by the suite. Empty when none.
	ObservedSubjectModels []string

	// ModelValidity is the run's model verification outcome, carried from
	// domain.TestResult. Empty means the run was not assessed.
	ModelValidity domain.ModelValidity

	// ModelValidityDetail is why the model is not verified; empty when
	// verified or not assessed.
	ModelValidityDetail string

	// ModelNoEvidenceReason is as in domain.TestResult.
	ModelNoEvidenceReason domain.NoEvidenceReason
}

// SubjectFailure is what a subject that exited non-zero told us. Zero-valued
// when the subject exited zero.
type SubjectFailure struct {
	ExitCode int
	// Stderr and RawOutput are truncated for display by the renderings,
	// never dropped by the model.
	Stderr    string
	RawOutput string
}

// Build assembles the model from what the suite produced. Pure, so both
// renderers can be golden-tested from a fixture model with no run behind it.
//
// Counts, TotalCost and InfrastructureFailures are derived here, once, from
// each test's aggregate — the same rule report.Result documents: no other
// consumer computes a count or a total of its own. The done repetitions, the
// partial mark and the harness versions are derived here for the same reason.
func Build(suiteID string, started, finished time.Time, tests []TestReport, catalogFolder string) Result {
	counts := map[domain.Verdict]int{}
	total := domain.CostReport{Attribution: domain.AttributionAttributed}
	infra := 0
	var totalResidual int

	for _, t := range tests {
		if t.Aggregate.Verdict != domain.VerdictNotRun {
			counts[t.Aggregate.Verdict]++
		}
		total = total.Add(t.Aggregate.TotalCost)
		infra += infrastructureFailures(t)
		totalResidual += t.Aggregate.TotalCost.UnknownRunResidual
	}

	errors := []ReportError{}
	if totalResidual > 0 {
		errors = append(errors, ReportError{
			Kind: ErrorUnknownRunResidual,
			Detail: fmt.Sprintf(
				"%d unknown-run usage record(s) could not be attributed after merging",
				totalResidual,
			),
			Count: totalResidual,
		})
	}

	verdict, label, unverified := modelSummary(tests)
	done := suiteProgress(tests)

	return Result{
		Partial:                done.partial,
		DoneRepetitions:        done.done,
		PlannedRepetitions:     done.planned,
		HarnessVersions:        done.versions,
		ModelVerdict:           verdict,
		ModelLabel:             label,
		UnverifiedRuns:         unverified,
		SchemaVersion:          SchemaVersion,
		SuiteID:                suiteID,
		StartedAt:              started,
		FinishedAt:             finished,
		Tests:                  done.tests,
		Counts:                 counts,
		TotalCost:              total,
		InfrastructureFailures: infra,
		CatalogFolder:          catalogFolder,
		Errors:                 errors,
	}
}

// infrastructureFailures is t's share of Result.InfrastructureFailures. A
// repetition whose two attempts failed differently is not an infrastructure
// failure of the aggregate, so its failed runs are counted here.
func infrastructureFailures(t TestReport) int {
	if t.Aggregate.InfrastructureFailure {
		return t.Aggregate.Excluded
	}
	n := 0
	for _, run := range t.Runs {
		if kind := run.FailureKind(); kind == FailureNotStarted || kind == FailureToolError {
			n++
		}
	}
	return n
}

// RenderText writes the human-readable terminal report.
//
// Both RenderText and RenderJSON are total functions over Result: an empty
// suite and an all-excluded suite render a well-formed document rather than
// a special case, so a caller parsing the output never has to branch on "no
// tests ran".
func RenderText(w io.Writer, r Result) error {
	return renderText(w, r)
}

// RenderJSON writes the versioned machine-readable report.
func RenderJSON(w io.Writer, r Result) error {
	return renderJSON(w, r)
}

// OutcomeClass names one visibly distinct outcome a run can exhibit.
//
// The obligation that an infrastructure fault must not read like a subject
// regression appears in the terminal report, in the machine-readable report
// and in the interactive frontend's detail view. Deriving it three times
// would let the three drift, so it is derived once, here.
type OutcomeClass string

const (
	ClassPass             OutcomeClass = "pass"
	ClassAssertionFailure OutcomeClass = "assertion_failure"
	ClassTimeout          OutcomeClass = "timeout"
	ClassStateIntegrity   OutcomeClass = "state_integrity"
	ClassCostUnattributed OutcomeClass = "cost_unattributed"

	// ClassSubjectFailure is a subject that exited non-zero.
	ClassSubjectFailure OutcomeClass = "subject_failure"

	// ClassCutoff is a run that was terminated by the hard subject cutoff
	// (stop_after_invocations). Present in Classify's output if and only if
	// TerminationReason equals domain.DispositionEarlyExit.
	ClassCutoff OutcomeClass = "cutoff"

	// ClassInfrastructure is a run that failed because of the test tool itself.
	ClassInfrastructure OutcomeClass = "infrastructure"

	// ClassReplyHeld is a run that failed because a reply was never released.
	ClassReplyHeld OutcomeClass = "reply_held"
)

// Classify reports every class a run exhibits, in a stable order. A run can
// exhibit more than one — a timed-out run whose cost was also unattributed
// is two facts, not a precedence question.
func Classify(r RunReport) []OutcomeClass {
	var out []OutcomeClass
	for _, reason := range r.Reasons {
		switch reason {
		case domain.ReasonAssertion:
			out = append(out, ClassAssertionFailure)
		case domain.ReasonTimeout:
			out = append(out, ClassTimeout)
		case domain.ReasonStateIntegrity:
			out = append(out, ClassStateIntegrity)
		case domain.ReasonInfrastructure:
			out = append(out, ClassInfrastructure)
		case domain.ReasonReplyHeld:
			out = append(out, ClassReplyHeld)
		}
	}
	for _, c := range r.Conditions {
		if c.Kind == domain.ConditionCostUnattributed {
			out = append(out, ClassCostUnattributed)
		}
	}
	if r.Subject.ExitCode != 0 {
		out = append(out, ClassSubjectFailure)
	}
	if r.TerminationReason == string(domain.DispositionEarlyExit) {
		out = append(out, ClassCutoff)
	}
	if len(out) == 0 && r.Verdict == domain.VerdictPass {
		out = append(out, ClassPass)
	}
	return out
}

// testClasses reports every non-pass class any of t's runs exhibits, unique
// and in first-occurrence order — the set the terminal and machine-readable
// reports both surface for one test.
func testClasses(t TestReport) []OutcomeClass {
	seen := map[OutcomeClass]bool{}
	var out []OutcomeClass
	for _, run := range t.Runs {
		for _, c := range Classify(run) {
			if c == ClassPass || seen[c] {
				continue
			}
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}
