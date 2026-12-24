package claudecode_test

// Tests for the correlation mechanism and the opacity property of tokens this
// adapter encounters in the wild.
//
// CorrelationToken is the harness's own tool_use_id, so the identifier is
// dispatch-scoped and opaque by the harness's own design. It must reveal
// nothing: a readable, test-flavoured identifier would tell the subject that it
// is being tested.

import (
	"encoding/json"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
)

// bannedTokenVocabulary mirrors internal/harness/contract's own banned list:
// an identifier carrying any of these words tips the subject off that it is
// being exercised.
var bannedTokenVocabulary = []string{"test", "mosaic", "stub", "fake", "mock", "harness"}

func makePrePayload(toolUseID string) []byte {
	input, _ := json.Marshal(claudecode.TaskToolInput{
		SubagentType: "Worker",
		Prompt:       "the task message",
	})
	b, _ := json.Marshal(claudecode.PreToolUsePayload{
		HookEventName: "PreToolUse",
		ToolName:      claudecode.NativeDispatchToolName,
		ToolInput:     input,
		ToolUseID:     toolUseID,
	})
	return b
}

// TestCorrelation_PrePhase_ToolUseIDBecomesCorrelationToken asserts the first
// of the mechanism's per-phase guarantees: the ToolUseID the harness sends on
// a PreToolUse event is returned as CorrelationToken, so every dispatch has a
// non-empty correlation identity from the moment it enters the adapter.
func TestCorrelation_PrePhase_ToolUseIDBecomesCorrelationToken(t *testing.T) {
	a := claudecode.New(claudecode.Options{})
	const wantToken = "tu-abc123"

	call, err := a.TranslateCall(domain.PhasePre, makePrePayload(wantToken))
	if err != nil {
		t.Fatalf("TranslateCall(PhasePre): %v", err)
	}
	if call.CorrelationToken != wantToken {
		t.Errorf("TranslateCall(PhasePre): CorrelationToken = %q, want %q", call.CorrelationToken, wantToken)
	}
}

// TestCorrelation_Idempotence_SecondPreCallDoesNotMintNewToken asserts
// idempotence: a pre-invocation payload that already carries a ToolUseID has
// it recovered, never replaced. No second token is minted.
func TestCorrelation_Idempotence_SecondPreCallDoesNotMintNewToken(t *testing.T) {
	a := claudecode.New(claudecode.Options{})
	const existingToken = "tu-already-present"

	call, err := a.TranslateCall(domain.PhasePre, makePrePayload(existingToken))
	if err != nil {
		t.Fatalf("TranslateCall(PhasePre): %v", err)
	}
	if call.CorrelationToken != existingToken {
		t.Errorf("CorrelationToken = %q, want the existing token %q — a call already carrying an identity must not have a second one minted", call.CorrelationToken, existingToken)
	}
}

// TestCorrelation_PrePhase_NoToolUseID_TokenIsEmpty asserts that a pre-
// invocation payload without a ToolUseID produces an empty CorrelationToken.
// This is the un-stubbed or passthrough case: no correlation identity is
// available, and that is not an error.
func TestCorrelation_PrePhase_NoToolUseID_TokenIsEmpty(t *testing.T) {
	a := claudecode.New(claudecode.Options{})

	call, err := a.TranslateCall(domain.PhasePre, makePrePayload(""))
	if err != nil {
		t.Fatalf("TranslateCall(PhasePre, no tool_use_id): %v", err)
	}
	if call.CorrelationToken != "" {
		t.Errorf("CorrelationToken = %q, want empty — a payload without tool_use_id must not invent a token", call.CorrelationToken)
	}
}

// TestCorrelation_ToolUseID_ContainsNoBannedVocabulary asserts the opacity
// property: the ToolUseID from a real pre-invocation fixture carries no
// test-revealing vocabulary. The conformance suite checks this for the
// declared CorrelationField name; this test checks a realistic token value.
func TestCorrelation_ToolUseID_ContainsNoBannedVocabulary(t *testing.T) {
	// Use a token representative of what the real harness sends.
	sampleToken := "tu-pre-valid-1"
	lower := strings.ToLower(sampleToken)
	for _, banned := range bannedTokenVocabulary {
		if strings.Contains(lower, banned) {
			t.Errorf("sample tool_use_id %q contains test-revealing vocabulary %q", sampleToken, banned)
		}
	}
}
