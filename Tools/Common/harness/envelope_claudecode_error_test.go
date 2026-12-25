package harness_test

// Tests for ClaudeCodeError: the harness's own error text, read from the last
// result entry of a Claude Code JSON output.

import (
	"testing"

	"mosaic-common/harness"
)

const usageLimitText = "You've hit your usage limit - resets 3pm (Europe/Prague)"

func claudeResultEntry(isError bool, text string) string {
	flag := "false"
	if isError {
		flag = "true"
	}
	return `{"type":"result","subtype":"success","is_error":` + flag + `,"result":` + jsonQuote(text) + `}`
}

func TestClaudeCodeError_ReturnsTheTextOfAFailedResultInEveryOutputShape(t *testing.T) {
	system := `{"type":"system","subtype":"init"}`
	failed := claudeResultEntry(true, usageLimitText)
	cases := map[string]string{
		"array":  "[" + system + "," + failed + "]",
		"object": failed,
		"stream": system + "\n" + failed + "\n",
	}
	for name, stdout := range cases {
		t.Run(name, func(t *testing.T) {
			message, ok := harness.ClaudeCodeError([]byte(stdout))

			if !ok || message != usageLimitText {
				t.Errorf("ClaudeCodeError = (%q, %v), want (%q, true)", message, ok, usageLimitText)
			}
		})
	}
}

func TestClaudeCodeError_JudgesTheLastResultEntry(t *testing.T) {
	stdout := "[" + claudeResultEntry(false, "first turn") + "," + claudeResultEntry(true, usageLimitText) + "]"

	message, ok := harness.ClaudeCodeError([]byte(stdout))

	if !ok || message != usageLimitText {
		t.Errorf("ClaudeCodeError = (%q, %v), want the last result's text", message, ok)
	}
}

func TestClaudeCodeError_IsNotOkWithoutAnErrorResult(t *testing.T) {
	cases := map[string]string{
		"successful result":      claudeResultEntry(false, "done"),
		"error before a success": "[" + claudeResultEntry(true, "early") + "," + claudeResultEntry(false, "done") + "]",
		"no result entry":        `[{"type":"system","subtype":"init"}]`,
		"not JSON":               "Not logged in",
		"empty":                  "",
	}
	for name, stdout := range cases {
		t.Run(name, func(t *testing.T) {
			if message, ok := harness.ClaudeCodeError([]byte(stdout)); ok {
				t.Errorf("ClaudeCodeError = (%q, true), want not ok", message)
			}
		})
	}
}
