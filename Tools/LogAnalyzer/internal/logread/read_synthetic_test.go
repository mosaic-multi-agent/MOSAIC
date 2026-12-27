package logread_test

// Entries with the model "<synthetic>" are written by Claude Code itself; no
// model produced them. Their usage records are not handed to the caller, while
// turn and invocation_end events still carry real information.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/logread"
)

const syntheticEnvelope = `{"schema_version":"1.3.0","timestamp":"2026-12-01T09:00:00Z","harness":"claude-code","session_id":"s","run_id":"20261201T090000Z-aa01",`

func readSyntheticLines(t *testing.T, lines ...string) ([]domain.Event, []domain.Finding) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "00_orchestrator_events.jsonl")
	var body strings.Builder
	for _, l := range lines {
		body.WriteString(syntheticEnvelope + l + "}\n")
	}
	if err := os.WriteFile(path, []byte(body.String()), 0o644); err != nil {
		t.Fatalf("write log: %v", err)
	}
	events, findings, err := logread.NewReader().ReadAll(context.Background(), path)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	return events, findings
}

func TestRead_SyntheticUsageRecord_IsNotVisited(t *testing.T) {
	events, findings := readSyntheticLines(t,
		`"event":"usage_record","record_id":"r1","model":"claude-sonnet-4","token_usage":{"input_tokens":5}`,
		`"event":"usage_record","record_id":"syn","model":"<synthetic>","token_usage":{"input_tokens":0,"output_tokens":0}`)

	if len(events) != 1 || events[0].UsageRecord == nil || events[0].UsageRecord.RecordID != "r1" {
		t.Fatalf("events = %+v, want only the real usage record r1", events)
	}
	if len(findings) != 0 {
		t.Errorf("findings = %+v, want none", findings)
	}
}

func TestRead_SyntheticUsageRecord_RaisesNoFindingAboutItsContent(t *testing.T) {
	_, findings := readSyntheticLines(t,
		`"event":"usage_record","record_id":"syn","model":"<synthetic>","token_usage":{"cache_creation_tokens":10,"cache_creation_5m_tokens":3,"cache_creation_1h_tokens":3}`)

	if len(findings) != 0 {
		t.Errorf("findings = %+v, want none for a record that is left out", findings)
	}
}

func TestRead_UsageRecordWithoutModel_IsStillVisited(t *testing.T) {
	events, _ := readSyntheticLines(t,
		`"event":"usage_record","record_id":"r1","token_usage":{"input_tokens":5}`)

	if len(events) != 1 {
		t.Errorf("events = %d, want the record without a model to be read as before", len(events))
	}
}

func TestRead_SyntheticTurnAndInvocationEnd_ArePassedOnUnchanged(t *testing.T) {
	events, _ := readSyntheticLines(t,
		`"event":"turn","role":"assistant","model":"<synthetic>","token_usage":{"input_tokens":0}`,
		`"event":"invocation_end","agent_instance_id":"w#1","status_code":"SUCCESS","model":"<synthetic>","token_usage":{"input_tokens":0}`)

	if len(events) != 2 {
		t.Fatalf("events = %d, want the turn and the invocation_end", len(events))
	}
	if events[0].Turn == nil || events[0].Turn.Model != "<synthetic>" {
		t.Errorf("turn = %+v, want it unchanged", events[0].Turn)
	}
	end := events[1].InvocationEnd
	if end == nil || end.Model != "<synthetic>" || end.StatusCode != "SUCCESS" {
		t.Errorf("invocation_end = %+v, want it unchanged", end)
	}
}
