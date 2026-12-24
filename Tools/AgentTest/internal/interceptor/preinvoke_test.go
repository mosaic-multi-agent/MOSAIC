package interceptor_test

// The pre call end to end within the process boundary, driven through the fake
// adapter: a native payload in, and out the other side an accept answer, a
// committed state increment, an appended start record, and the stub's declared
// side-effect files on disk.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
)

func TestRun_PreInvocation_StubbedCall_AcceptsAndCommitsEndToEnd(t *testing.T) {
	// Arrange
	id := domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "researcher"}
	registry := domain.StubRegistry{
		SchemaVersion: 1,
		TestID:        "stage12-example",
		OnUnmatched:   domain.UnmatchedHalt,
		Stubs: []domain.Stub{{
			Match:    domain.StubMatch{Identity: id, Invocation: 1},
			Response: json.RawMessage(`{"status_code":"SUCCESS"}`),
			SideEffects: []domain.FileEffect{
				{Path: "artifact.md", Content: "hello from the stub"},
			},
		}},
	}
	h := newHarness(t, baseState(), registry)
	native := encodePre(t, id, "corr-1", "researcher#1", "do work")

	// Act
	reply, exitCode, _ := run(t, h.Config, domain.PhasePre, native)

	// Assert: the answer, which does not carry the reply yet
	if exitCode != 0 {
		t.Fatalf("Run returned exit code %d, want 0", exitCode)
	}
	got := decodeReply(t, reply)
	if got.Kind != "accept" || got.Token != "corr-1" {
		t.Fatalf("reply = kind %q token %q, want accept for corr-1", got.Kind, got.Token)
	}
	if len(got.Body) != 0 {
		t.Errorf("reply Body = %s, want none before the release", got.Body)
	}

	// Assert: the committed state increment
	state := readState(t, h.Store)
	if state.SequenceCounter != 1 {
		t.Errorf("SequenceCounter = %d, want 1", state.SequenceCounter)
	}
	if state.CollaboratorCounters[id.Key()] != 1 {
		t.Errorf("CollaboratorCounters[%q] = %d, want 1", id.Key(), state.CollaboratorCounters[id.Key()])
	}
	if len(state.Dispatches) != 1 {
		t.Fatalf("Dispatches = %+v, want one", state.Dispatches)
	}
	d := state.Dispatches[0]
	if d.CorrelationToken != "corr-1" || d.State != domain.DispatchWaiting || d.Reply != `{"status_code":"SUCCESS"}` {
		t.Errorf("dispatch = %+v, want corr-1 waiting with the stub response verbatim", d)
	}

	// Assert: the appended start record
	records := readLog(t, h.Log)
	if len(records) != 1 {
		t.Fatalf("expected exactly one log record, got %d: %+v", len(records), records)
	}
	rec := records[0]
	if rec.Kind != domain.RecordStart {
		t.Errorf("record Kind = %q, want %q", rec.Kind, domain.RecordStart)
	}
	if rec.Outcome != domain.OutcomeAccept {
		t.Errorf("record Outcome = %q, want %q", rec.Outcome, domain.OutcomeAccept)
	}
	if rec.CorrelationToken != "corr-1" {
		t.Errorf("record CorrelationToken = %q, want %q", rec.CorrelationToken, "corr-1")
	}
	if rec.Seq != 1 || rec.Ordinal != 1 {
		t.Errorf("record Seq/Ordinal = %d/%d, want 1/1", rec.Seq, rec.Ordinal)
	}

	// Assert: the stub's declared side-effect file on disk
	content, err := os.ReadFile(filepath.Join(h.SubjectDir, "artifact.md"))
	if err != nil {
		t.Fatalf("expected the stub's side effect on disk, ReadFile: %v", err)
	}
	if string(content) != "hello from the stub" {
		t.Errorf("side-effect content = %q, want %q", content, "hello from the stub")
	}
}
