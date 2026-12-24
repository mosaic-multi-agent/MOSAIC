package report

import (
	"strings"

	"mosaic-agent-test/internal/domain"
)

// ModelLabel is the run's model label: its observed subject model(s) when
// ModelValidity == ModelVerified, otherwise "". The selection is never a label.
func (r RunReport) ModelLabel() string {
	if r.ModelValidity != domain.ModelVerified {
		return ""
	}
	return strings.Join(r.ObservedSubjectModels, ", ")
}

// modelSummary is the suite-level model verdict derived from every run: the
// verdict, the label shared by all runs (empty unless verified and common)
// and the number of runs whose model is unverified.
func modelSummary(tests []TestReport) (domain.ModelVerdict, string, int) {
	runs, unverified, noResult := 0, 0, 0
	label, common := "", true
	for _, t := range tests {
		for _, run := range t.Runs {
			runs++
			switch run.FailureKind() {
			case FailureModelUnverified:
				unverified++
				continue
			case FailureNotStarted, FailureToolError:
				noResult++
				continue
			}
			l := run.ModelLabel()
			switch {
			case l == "":
				common = false
			case label == "":
				label = l
			case label != l:
				common = false
			}
		}
	}
	switch {
	case runs == 0 || unverified > 0:
		return domain.ModelVerdictUnverified, "", unverified
	case noResult > 0:
		return domain.ModelVerdictNoResult, "", 0
	}
	if !common {
		label = ""
	}
	return domain.ModelVerdictVerified, label, 0
}

// modelVerification is the wire name of a run's validity; the empty value is
// "not_assessed".
func modelVerification(v domain.ModelValidity) string {
	if v == "" {
		return "not_assessed"
	}
	return string(v)
}

func totalRuns(r Result) int {
	n := 0
	for _, t := range r.Tests {
		n += len(t.Runs)
	}
	return n
}

// ModelStatus is "Model: <label>" for a verified session with a common label,
// "" otherwise. FailureStatements says why a session is not verified.
func (s Session) ModelStatus() string {
	if s.ModelVerdict != domain.ModelVerdictVerified || s.ModelLabel == "" {
		return ""
	}
	return "Model: " + s.ModelLabel
}

// sessionModelSummary combines the suites' verdicts. An unverified run in any
// suite wins over a run without a model result, which wins over a suite
// without runs. The label is the one the verified suites share, empty when
// they differ or when the session is not verified.
func sessionModelSummary(suites []Result) (domain.ModelVerdict, string, int) {
	unverified, label, common := 0, "", true
	noResult, notVerified := false, len(suites) == 0
	for _, s := range suites {
		unverified += s.UnverifiedRuns
		switch s.ModelVerdict {
		case domain.ModelVerdictVerified:
		case domain.ModelVerdictNoResult:
			noResult = true
			continue
		default:
			notVerified = true
			continue
		}
		switch {
		case s.ModelLabel == "":
			common = false
		case label == "":
			label = s.ModelLabel
		case label != s.ModelLabel:
			common = false
		}
	}
	switch {
	case unverified > 0:
		return domain.ModelVerdictUnverified, "", unverified
	case noResult:
		return domain.ModelVerdictNoResult, "", 0
	case notVerified:
		return domain.ModelVerdictUnverified, "", 0
	}
	if !common {
		label = ""
	}
	return domain.ModelVerdictVerified, label, 0
}
