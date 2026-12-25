package claudecode_test

// Tests for the evidence DecodeEnvelope keeps about failed launches and killed
// runs: raw output, error output, exit code and the harness's own message.

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

const limitText = "You've hit your usage limit - resets 3pm (Europe/Prague)"

const limitResult = `{"type":"result","subtype":"success","is_error":true,"api_error_status":429,` +
	`"result":"You've hit your usage limit - resets 3pm (Europe/Prague)"}`

func decodeResponse(t *testing.T, res commonharness.Response, runErr error) domain.SubjectResult {
	t.Helper()
	result, err := claudecode.DecodeEnvelope(res, runErr)
	if err != nil {
		t.Fatalf("DecodeEnvelope: %v", err)
	}
	return result
}

func TestDecodeEnvelope_KilledRun_KeepsItsOutput(t *testing.T) {
	cases := map[string]error{
		"adapter limit":     commonharness.ErrTimeout,
		"no-output limit":   fmt.Errorf("%w: %w", commonharness.ErrNoOutput, commonharness.ErrTimeout),
		"caller's deadline": commonharness.ErrCancelled,
	}
	for name, runErr := range cases {
		t.Run(name, func(t *testing.T) {
			res := commonharness.Response{
				Stdout: []byte("partial output"), Stderr: "partial errors", ExitCode: 1, Duration: time.Minute,
			}

			result := decodeResponse(t, res, runErr)

			if result.RawOutput != "partial output" || result.Stderr != "partial errors" || result.ExitCode != 1 {
				t.Errorf("RawOutput/Stderr/ExitCode = %q/%q/%d, want the response's",
					result.RawOutput, result.Stderr, result.ExitCode)
			}
			if result.InProviderRetry {
				t.Errorf("InProviderRetry = true; this harness gives no structured retry evidence")
			}
		})
	}
}

func TestDecodeEnvelope_ZeroExitWithErrorResult_IsAFailedSpawnWithTheHarnessText(t *testing.T) {
	stdout := `[{"type":"system","subtype":"init"},` + limitResult + `]`

	res := commonharness.Response{Stdout: []byte(stdout), Stderr: "error output"}

	result := decodeResponse(t, res, nil)

	if result.Stderr != "error output" {
		t.Errorf("Stderr = %q, want the response's", result.Stderr)
	}
	if result.Disposition != domain.DispositionSpawnFailed {
		t.Errorf("Disposition = %q, want %q", result.Disposition, domain.DispositionSpawnFailed)
	}
	if result.HarnessError != limitText {
		t.Errorf("HarnessError = %q, want %q", result.HarnessError, limitText)
	}
	if result.RawOutput != stdout {
		t.Errorf("RawOutput = %q, want the whole output", result.RawOutput)
	}
}

func TestDecodeEnvelope_NonZeroExitWithErrorResult_CarriesTheHarnessText(t *testing.T) {
	res := commonharness.Response{Stdout: []byte("[" + limitResult + "]"), ExitCode: 1}

	result := decodeResponse(t, res, fmt.Errorf("%w: exit status 1", commonharness.ErrNonZeroExit))

	if result.Disposition != domain.DispositionSpawnFailed || result.HarnessError != limitText {
		t.Errorf("Disposition/HarnessError = %q/%q, want spawn_failed with the usage-limit text",
			result.Disposition, result.HarnessError)
	}
}

func TestDecodeEnvelope_TurnLimitAndHookStop_KeepTheirDispositionWithAnErrorResult(t *testing.T) {
	hookStopped := `{"type":"result","subtype":"success","is_error":true,"terminal_reason":"hook_stopped","result":"x"}`
	cases := map[string]struct {
		stdout []byte
		want   domain.RunDisposition
	}{
		"turn limit": {envelopeFixture(t, "turn_limit.json"), domain.DispositionTurnLimit},
		"hook stop":  {[]byte(hookStopped), domain.DispositionInfrastructureStop},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			result := decodeResponse(t, commonharness.Response{Stdout: tc.stdout}, nil)

			if result.Disposition != tc.want {
				t.Errorf("Disposition = %q, want %q", result.Disposition, tc.want)
			}
		})
	}
}

func TestDecodeEnvelope_StartFailure_CarriesTheStartError(t *testing.T) {
	runErr := fmt.Errorf("%w: %v", commonharness.ErrExecutableNotFound, errors.New("claude-is-missing"))

	result := decodeResponse(t, commonharness.Response{}, runErr)

	if !strings.Contains(result.HarnessError, "claude-is-missing") {
		t.Errorf("HarnessError = %q, want the start error", result.HarnessError)
	}
}

func TestDecodeEnvelope_SuccessfulRun_HasNoHarnessError(t *testing.T) {
	result := decodeResponse(t, commonharness.Response{Stdout: envelopeFixture(t, "completed.json")}, nil)

	if result.Disposition != domain.DispositionCompleted || result.HarnessError != "" {
		t.Errorf("Disposition/HarnessError = %q/%q, want completed and no error",
			result.Disposition, result.HarnessError)
	}
}
