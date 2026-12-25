package harness_test

// Tests for the provider-retry facts ParseOpenCodeV2Stream reads from a
// stream: whether a session was still retrying at its end, and the message of
// the last retry line.

import "testing"

func v2Retry(session, message string) string {
	return `{"type":"retry","sessionID":"` + session + `","attempt":2,"nextRetryAt":1900000000000,` +
		`"error":{"type":"provider.rate-limit","message":` + jsonQuote(message) + `}}`
}

func TestParseOpenCodeV2Stream_InProviderRetry(t *testing.T) {
	const otherFinish = `{"type":"step_finish","sessionID":"ses_other","part":{"reason":"stop"}}`
	cases := []struct {
		name  string
		lines []string
		want  bool
	}{
		{"no retry", []string{v2StepStart, v2Text("a"), v2Finish("stop")}, false},
		{"ends in a retry", []string{v2StepStart, v2Retry("ses_syn", "slow down")}, true},
		{"ends after several retries", []string{v2Retry("ses_syn", "one"), v2Retry("ses_syn", "two")}, true},
		{"text follows the retry", []string{v2Retry("ses_syn", "slow down"), v2Text("a")}, false},
		{"tool use follows the retry", []string{v2Retry("ses_syn", "slow down"), v2Tool("read", "completed", "x")}, false},
		{"step finish follows the retry", []string{v2Retry("ses_syn", "slow down"), v2Finish("stop")}, false},
		{"error ends the retry", []string{v2Retry("ses_syn", "slow down"), v2Error("provider.rate-limit", "gave up")}, false},
		{"another session goes on", []string{v2Retry("ses_syn", "slow down"), otherFinish}, true},
		{"incomplete last line", []string{v2Retry("ses_syn", "slow down"), `{"type":"step_fin`}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseV2(t, v2Stream(tc.lines...))

			if got.InProviderRetry != tc.want {
				t.Errorf("InProviderRetry = %v, want %v", got.InProviderRetry, tc.want)
			}
		})
	}
}

func TestParseOpenCodeV2Stream_RetryMessageIsTheLastRetrysEvenWhenOver(t *testing.T) {
	got := parseV2(t, v2Stream(
		v2Retry("ses_syn", "first"), v2Retry("ses_syn", "second"), v2Text("a"), v2Finish("stop")))

	if got.RetryMessage != "second" {
		t.Errorf("RetryMessage = %q, want %q", got.RetryMessage, "second")
	}
}

func TestParseOpenCodeV2Stream_RetryMessageIsEmptyWithoutARetry(t *testing.T) {
	got := parseV2(t, v2Stream(v2StepStart, v2Error("unknown", "boom")))

	if got.RetryMessage != "" {
		t.Errorf("RetryMessage = %q, want empty", got.RetryMessage)
	}
}
