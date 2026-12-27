package transcript_test

// Messages Claude Code writes itself name the model "<synthetic>", on the
// message or on the record. They are no model calls and are left out of the
// assistant ids.

import (
	"context"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/transcript"
)

var syntheticTranscript = []byte(strings.Join([]string{
	`{"type":"user","uuid":"u1","message":{"role":"user","content":"Do it."}}`,
	`{"type":"assistant","uuid":"a1","message":{"id":"real-1","model":"claude-sonnet-4"}}`,
	`{"type":"assistant","uuid":"a2","message":{"id":"syn-message","model":"<synthetic>"}}`,
	`{"type":"assistant","uuid":"a3","model":"<synthetic>","message":{"id":"syn-record"}}`,
	`{"type":"assistant","uuid":"a4","message":{"id":"no-model"}}`,
}, "\n") + "\n")

var syntheticWant = []string{"real-1", "no-model"}

func TestTranscripts_ClaudeAgent_LeavesSyntheticMessagesOutOfTheAssistantIDs(t *testing.T) {
	root := t.TempDir()
	run := withAgent(t, newRun(t, root, runA), agentHint, syntheticTranscript, claudeFormat)

	got := transcript.NewReader().Transcripts(context.Background(), logsRoot(root, run))

	f := findAgent(t, got, agentHint)
	if !equalStrings(f.AssistantIDs, syntheticWant) {
		t.Errorf("AssistantIDs = %v, want %v", f.AssistantIDs, syntheticWant)
	}
}

func TestTranscripts_ClaudeOrchestrator_LeavesSyntheticMessagesOutOfTheAssistantIDs(t *testing.T) {
	root := t.TempDir()
	run := withOrchestrator(t, newRun(t, root, runA), syntheticTranscript, claudeFormat)

	got := transcript.NewReader().Transcripts(context.Background(), logsRoot(root, run))

	if len(got) != 1 {
		t.Fatalf("facts = %+v, want one transcript", got)
	}
	if !equalStrings(got[0].AssistantIDs, syntheticWant) {
		t.Errorf("AssistantIDs = %v, want %v", got[0].AssistantIDs, syntheticWant)
	}
}
