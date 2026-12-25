package suite

import (
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/report"
)

// subjectFailure is what the report says about the subject process of a run.
// A process the tool killed on purpose has a non-zero exit code too, which says
// nothing about the subject.
func subjectFailure(r domain.TestResult) report.SubjectFailure {
	sr := r.SubjectResult
	if killedOnPurpose(r) {
		return report.SubjectFailure{}
	}
	return report.SubjectFailure{ExitCode: sr.ExitCode, Stderr: sr.Stderr, RawOutput: sr.RawOutput}
}

func killedOnPurpose(r domain.TestResult) bool {
	sr := r.SubjectResult
	switch {
	case sr.Cancelled, sr.Disposition == domain.DispositionEarlyExit:
		return true
	case sr.Disposition == domain.DispositionTimedOut:
		return !evaluate.IsFailedLaunch(r)
	case sr.Disposition == domain.DispositionInfrastructureStop:
		return sr.ExitCode != 0
	}
	return false
}
