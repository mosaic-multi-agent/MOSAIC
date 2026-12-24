package report

import (
	"fmt"
	"strings"

	"mosaic-agent-test/internal/domain"
)

// FailureKind sorts a failed run by what its failure says about the subject
// model.
type FailureKind string

const (
	// FailureNotStarted is a run whose subject did not start.
	FailureNotStarted FailureKind = "not_started"
	// FailureToolError is a run that hit a fault of the test tool itself.
	FailureToolError FailureKind = "tool_error"
	// FailureModelUnverified is a run whose subject model is not verified.
	FailureModelUnverified FailureKind = "model_unverified"
)

// FailureStatement is one kind of failed run, worded for display.
type FailureStatement struct {
	Kind     FailureKind
	Headline string
	Causes   []string // one entry per run, in report order; never merged
}

// FailureKind is the run's kind, or "" for a run that is none of them. The
// first matching rule wins.
func (r RunReport) FailureKind() FailureKind {
	verified := r.ModelValidity == domain.ModelVerified
	switch {
	case r.contradictsSelection():
		return FailureModelUnverified
	case r.hasCondition(domain.ConditionRunNotStarted):
		return FailureNotStarted
	case r.hasCondition(domain.ConditionInfrastructureFault):
		return FailureToolError
	case !verified && r.hasCondition(domain.ConditionSubjectNeverStarted):
		return FailureNotStarted
	case !verified:
		return FailureModelUnverified
	}
	return ""
}

// contradictsSelection reports evidence that always leaves the model
// unverified, whatever else went wrong: another model than the selected one,
// or usage that cannot be assigned to the selected model.
func (r RunReport) contradictsSelection() bool {
	if r.ModelValidity == domain.ModelMismatch {
		return true
	}
	switch r.ModelNoEvidenceReason {
	case domain.NoEvidenceUnattributedUsage,
		domain.NoEvidenceUnidentifiedRequests,
		domain.NoEvidenceEmptyProvider:
		return true
	}
	return false
}

func (r RunReport) hasCondition(kind domain.RunConditionKind) bool {
	return len(r.conditionDetails(kind)) > 0
}

// conditionDetails is the detail of every condition of the kind, in order.
func (r RunReport) conditionDetails(kind domain.RunConditionKind) []string {
	var details []string
	for _, c := range r.Conditions {
		if c.Kind == kind {
			details = append(details, c.Detail)
		}
	}
	return details
}

// FailureCause is the full reason for FailureKind. Empty only when the kind is "".
func (r RunReport) FailureCause() string {
	switch r.FailureKind() {
	case FailureNotStarted:
		if d := r.conditionDetails(domain.ConditionRunNotStarted); len(d) > 0 {
			return d[0]
		}
		return strings.Join(r.conditionDetails(domain.ConditionSubjectNeverStarted), "; ")
	case FailureToolError:
		return strings.Join(r.conditionDetails(domain.ConditionInfrastructureFault), "; ")
	case FailureModelUnverified:
		switch {
		case r.ModelValidityDetail != "":
			return r.ModelValidityDetail
		case r.ModelValidity == "":
			return "the subject model was not assessed"
		}
		return "no reason was recorded"
	}
	return ""
}

// Shown returns a copy of the run for human-readable output, without
// statements that contradict its kind. The receiver is not modified.
func (r RunReport) Shown() RunReport {
	kind := r.FailureKind()
	if kind != FailureNotStarted && kind != FailureToolError {
		return r
	}
	out := r
	out.Reasons = withoutReason(r.Reasons, domain.ReasonModelUnverified)
	if kind == FailureToolError {
		r.hideNeverStarted(&out)
	}
	return out
}

// hideNeverStarted removes the refusal to start from out, a copy of r, and
// gives assertions that repeated it the run's own cause instead.
func (r RunReport) hideNeverStarted(out *RunReport) {
	refusals := r.conditionDetails(domain.ConditionSubjectNeverStarted)
	if len(refusals) == 0 {
		return
	}
	out.Conditions = nil
	for _, c := range r.Conditions {
		if c.Kind != domain.ConditionSubjectNeverStarted {
			out.Conditions = append(out.Conditions, c)
		}
	}
	cause := r.FailureCause()
	out.Assertions = append([]domain.AssertionResult(nil), r.Assertions...)
	for i, a := range out.Assertions {
		if a.Outcome == domain.AssertionNotEvaluated && a.Detail == refusals[0] {
			out.Assertions[i].Detail = cause
		}
	}
}

func withoutReason(reasons []domain.FailureReason, drop domain.FailureReason) []domain.FailureReason {
	var kept []domain.FailureReason
	for _, reason := range reasons {
		if reason != drop {
			kept = append(kept, reason)
		}
	}
	return kept
}

// FailureStatements is at most one statement per kind that has runs. A result
// without any run states that its model is unverified.
func (r Result) FailureStatements() []FailureStatement {
	if totalRuns(r) == 0 {
		return []FailureStatement{unverifiedWithoutRuns("no runs were evaluated")}
	}
	return statementsOf(collectCauses([]Result{r}))
}

// FailureStatements is at most one statement per kind, over all suites.
func (s Session) FailureStatements() []FailureStatement {
	runs, emptySuite := 0, false
	for _, suite := range s.Suites {
		n := totalRuns(suite)
		runs += n
		emptySuite = emptySuite || n == 0
	}
	if runs == 0 {
		return []FailureStatement{unverifiedWithoutRuns("no runs were evaluated")}
	}
	statements := statementsOf(collectCauses(s.Suites))
	if len(statements) == 0 && emptySuite {
		return []FailureStatement{unverifiedWithoutRuns("a suite evaluated no runs")}
	}
	return statements
}

// collectCauses gathers one cause line per failed run, by kind, in report
// order. With more than one suite each line names its suite.
func collectCauses(suites []Result) map[FailureKind][]string {
	oneLine := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ")
	causes := map[FailureKind][]string{}
	for _, suite := range suites {
		prefix := ""
		if len(suites) > 1 {
			prefix = suite.SuiteID + " / "
		}
		for _, t := range suite.Tests {
			for _, run := range t.Runs {
				kind := run.FailureKind()
				if kind == "" {
					continue
				}
				causes[kind] = append(causes[kind], fmt.Sprintf("%s%s [run %d]: %s",
					prefix, t.TestName, run.Key.RunNumber, oneLine.Replace(run.FailureCause())))
			}
		}
	}
	return causes
}

// statementsOf words the collected causes, in the fixed order of the kinds.
func statementsOf(causes map[FailureKind][]string) []FailureStatement {
	var out []FailureStatement
	for _, kind := range []FailureKind{FailureNotStarted, FailureToolError, FailureModelUnverified} {
		if n := len(causes[kind]); n > 0 {
			out = append(out, FailureStatement{Kind: kind, Headline: headline(kind, n), Causes: causes[kind]})
		}
	}
	return out
}

func headline(kind FailureKind, runs int) string {
	switch kind {
	case FailureNotStarted:
		return fmt.Sprintf("RUNS NOT STARTED: %d run(s) did not start", runs)
	case FailureToolError:
		return fmt.Sprintf("TOOL ERROR: %d run(s) hit a tool/infrastructure error", runs)
	}
	return unverifiedHeadline(fmt.Sprintf("%d run(s) have no verified subject model", runs))
}

// unverifiedHeadline names no model: an unverified result is not a model result.
func unverifiedHeadline(what string) string {
	return "MODEL UNVERIFIED: " + what + "; this is not a model result"
}

func unverifiedWithoutRuns(what string) FailureStatement {
	return FailureStatement{Kind: FailureModelUnverified, Headline: unverifiedHeadline(what)}
}
