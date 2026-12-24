package claudecode_test

// A run a hook stopped still reports the success subtype and exit code 0. Its
// terminal reason is what tells it apart, and it must not read as a completed
// run: the only hook answer that stops a run is the tool's own refusal.

import (
	"testing"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

const hookStoppedEntry = `{"type":"result","subtype":"success","is_error":false,` +
	`"terminal_reason":"hook_stopped","result":""}`

func decodeClean(t *testing.T, stdout []byte) domain.SubjectResult {
	t.Helper()
	result, err := claudecode.DecodeEnvelope(commonharness.Response{Stdout: stdout}, nil)
	if err != nil {
		t.Fatalf("DecodeEnvelope: %v", err)
	}
	return result
}

func TestDecodeEnvelope_StoppedByAHookIsAnInfrastructureStopDespiteSuccessSubtype(t *testing.T) {
	for name, stdout := range map[string][]byte{
		"event array":   envelopeFixture(t, "hook_stopped.json"),
		"single object": []byte(hookStoppedEntry),
	} {
		t.Run(name, func(t *testing.T) {
			result := decodeClean(t, stdout)

			if result.Disposition != domain.DispositionInfrastructureStop {
				t.Errorf("Disposition = %q, want %q", result.Disposition, domain.DispositionInfrastructureStop)
			}
			if result.RawOutput != string(stdout) {
				t.Errorf("RawOutput = %q, want the envelope as received", result.RawOutput)
			}
		})
	}
}

func TestDecodeEnvelope_OrdinaryTerminalReasonStaysCompleted(t *testing.T) {
	for name, answer := range map[string]string{
		"plain answer":                  "done",
		"answer mentioning a hook stop": `the terminal_reason was \"hook_stopped\"`,
	} {
		t.Run(name, func(t *testing.T) {
			stdout := []byte(`[{"type":"result","subtype":"success","terminal_reason":"completed","result":"` +
				answer + `"}]`)

			result := decodeClean(t, stdout)

			if result.Disposition != domain.DispositionCompleted {
				t.Errorf("Disposition = %q, want %q", result.Disposition, domain.DispositionCompleted)
			}
		})
	}
}
