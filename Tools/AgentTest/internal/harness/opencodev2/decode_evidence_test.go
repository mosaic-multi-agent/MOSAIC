package opencodev2_test

// Tests for the evidence DecodeEnvelope keeps about killed runs and failed
// launches, including the provider-retry facts of the stream.

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
)

func v2RetryLine(message string) string {
	return `{"type":"retry","sessionID":"ses_1","attempt":2,"error":{"type":"provider.rate-limit","message":` +
		jsonQuote(message) + `}}`
}

func killedResponse(lines ...string) commonharness.Response {
	return commonharness.Response{Stdout: v2Stream(lines...), Stderr: "partial errors", ExitCode: 1}
}

func TestDecodeEnvelope_KilledRun_KeepsOutputAndReadsRetryState(t *testing.T) {
	progressed := `{"type":"text","sessionID":"ses_1","part":{"type":"text","text":"on"}}`
	cases := []struct {
		name        string
		lines       []string
		wantRetry   bool
		wantMessage string
	}{
		{"in provider retries", []string{v2RetryLine("rate limited")}, true, "rate limited"},
		{"retries already over", []string{v2RetryLine("rate limited"), progressed}, false, "rate limited"},
		{"no retries", []string{progressed}, false, ""},
	}
	errs := map[string]error{
		"adapter limit":     commonharness.ErrTimeout,
		"caller's deadline": commonharness.ErrCancelled,
	}
	for _, tc := range cases {
		for errName, runErr := range errs {
			t.Run(tc.name+"/"+errName, func(t *testing.T) {
				res := killedResponse(tc.lines...)

				result := decode(t, res, runErr)

				if result.RawOutput != string(res.Stdout) || result.ExitCode != 1 ||
					!strings.Contains(result.Stderr, "partial errors") {
					t.Errorf("RawOutput/Stderr/ExitCode = %q/%q/%d, want the response's",
						result.RawOutput, result.Stderr, result.ExitCode)
				}
				if result.InProviderRetry != tc.wantRetry {
					t.Errorf("InProviderRetry = %v, want %v", result.InProviderRetry, tc.wantRetry)
				}
				if result.HarnessError != tc.wantMessage {
					t.Errorf("HarnessError = %q, want %q", result.HarnessError, tc.wantMessage)
				}
			})
		}
	}
}

func TestDecodeEnvelope_FailedRun_HarnessErrorIsTheStreamsError(t *testing.T) {
	res := commonharness.Response{
		Stdout:   v2Stream(v2RetryLine("rate limited"), v2Error("provider.rate-limit", "quota exceeded")),
		ExitCode: 1,
	}

	result := decode(t, res, nonZeroExit())

	if result.Disposition != domain.DispositionSpawnFailed || result.HarnessError != "quota exceeded" {
		t.Errorf("Disposition/HarnessError = %q/%q, want spawn_failed / %q",
			result.Disposition, result.HarnessError, "quota exceeded")
	}
}

func TestDecodeEnvelope_StartFailure_CarriesTheStartError(t *testing.T) {
	runErr := fmt.Errorf("%w: %v", commonharness.ErrExecutableNotFound, errors.New("opencode-is-missing"))

	result := decode(t, commonharness.Response{}, runErr)

	if !strings.Contains(result.HarnessError, "opencode-is-missing") {
		t.Errorf("HarnessError = %q, want the start error", result.HarnessError)
	}
}
