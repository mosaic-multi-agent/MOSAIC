package harness_test

// Tests for the Response of a killed invocation: what the process had written
// before the kill is returned to the caller together with the kill's error.

import (
	"errors"
	"strings"
	"testing"

	"mosaic-common/harness"
)

func TestRun_KilledProcess_ReturnsTheOutputReceivedUntilTheKill(t *testing.T) {
	cases := []struct {
		name    string
		reason  string
		wantErr error
	}{
		{"invocation timeout", "timeout", harness.ErrTimeout},
		{"no-output timeout", "no_output", harness.ErrNoOutput},
		{"context cancellation", "cancelled", harness.ErrCancelled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runKilled(t, tc.reason, &hookSink{})

			if !errors.Is(r.err, tc.wantErr) {
				t.Fatalf("want %v, got %v", tc.wantErr, r.err)
			}
			if string(r.resp.Stdout) != killPartialStdout {
				t.Errorf("Stdout = %q, want %q", r.resp.Stdout, killPartialStdout)
			}
			if !strings.Contains(r.resp.Stderr, "err-before-kill") {
				t.Errorf("Stderr = %q, want the text written before the kill", r.resp.Stderr)
			}
			if r.resp.ExitCode == 0 {
				t.Errorf("ExitCode = 0, want the system's exit code of a killed process")
			}
			if r.resp.Duration <= 0 {
				t.Errorf("Duration = %v, want the time the invocation ran", r.resp.Duration)
			}
			if r.resp.Text != "" || len(r.resp.Protocol) != 0 {
				t.Errorf("want no Text or Protocol, got %q / %q", r.resp.Text, r.resp.Protocol)
			}
		})
	}
}
