package opencodev2

import (
	"errors"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
)

// DecodeEnvelope maps a finished V2 invocation onto the subject's result. It
// is a package-level function because the launcher consumes it as a value.
//
// An exit code alone decides nothing for V2: the stream is always judged by
// the shared verdict. A failure keeps its cause as the first line of Stderr
// (followed by the process's own stderr), which is where the neutral readers
// look. DispositionEarlyExit is never produced here; the supervisor observes
// it. The function never returns a non-nil error: every failure degrades to
// a disposition.
func DecodeEnvelope(res commonharness.Response, runErr error) (domain.SubjectResult, error) {
	if errors.Is(runErr, commonharness.ErrTimeout) {
		return withStreamEvidence(domain.SubjectResult{
			Disposition: domain.DispositionTimedOut,
			RawOutput:   string(res.Stdout),
			ExitCode:    res.ExitCode,
			Stderr:      res.Stderr,
			Duration:    res.Duration,
		}, res.Stdout), nil
	}

	text, err := commonharness.OpenCodeV2Verdict(res, runErr)
	if err != nil {
		stderr := err.Error()
		if res.Stderr != "" {
			stderr += "\n" + res.Stderr
		}
		failed := domain.SubjectResult{
			Disposition: domain.DispositionSpawnFailed,
			RawOutput:   string(res.Stdout),
			ExitCode:    res.ExitCode,
			Stderr:      stderr,
			Duration:    res.Duration,
		}
		if errors.Is(runErr, commonharness.ErrExecutableNotFound) {
			failed.HarnessError = runErr.Error()
			return failed, nil
		}
		return withStreamEvidence(failed, res.Stdout), nil
	}

	protocolMessage := text
	if protocol, perr := commonharness.ExtractProtocolJSON(text); perr == nil {
		protocolMessage = string(protocol)
	}
	return domain.SubjectResult{
		Disposition:     domain.DispositionCompleted,
		ProtocolMessage: protocolMessage,
		RawOutput:       string(res.Stdout),
		ExitCode:        res.ExitCode,
		Stderr:          res.Stderr,
		Duration:        res.Duration,
	}, nil
}

// withStreamEvidence adds what the stream of a failed or killed run says about
// the harness: its error message and whether it was still retrying. A stream
// that cannot be parsed adds nothing.
func withStreamEvidence(result domain.SubjectResult, stdout []byte) domain.SubjectResult {
	stream, err := commonharness.ParseOpenCodeV2Stream(stdout)
	if err != nil {
		return result
	}
	result.InProviderRetry = stream.InProviderRetry
	result.HarnessError = stream.RetryMessage
	if stream.Error != nil {
		result.HarnessError = stream.Error.Message
	}
	return result
}
