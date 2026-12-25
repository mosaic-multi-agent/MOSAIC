package evaluate

import (
	"fmt"
	"strings"

	"mosaic-agent-test/internal/domain"
)

// IsFailedLaunch reports whether the run gave no evidence about the subject.
func IsFailedLaunch(r domain.TestResult) bool {
	return !r.SubjectResult.Cancelled && r.SubjectResult.FailedStart()
}

// LaunchFailureMessage is the text to show for a failed launch; never empty.
func LaunchFailureMessage(r domain.TestResult) string {
	return launchFailureText(r.SubjectResult)
}

// launchFailureText is the harness's own message, else the first non-blank line
// of the error output, else a text naming the exit code.
func launchFailureText(sr domain.SubjectResult) string {
	if strings.TrimSpace(sr.HarnessError) != "" {
		return sr.HarnessError
	}
	for _, line := range strings.Split(sr.Stderr, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return fmt.Sprintf("subject process did not start (exit code %d)", sr.ExitCode)
}
