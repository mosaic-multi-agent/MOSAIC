package intercept_test

// Shared fixtures for the direct delivery tests: a small session that feeds
// each decision's state delta back into the run state, the way the shell does.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/intercept"
)

const directNeutralMessage = "This operation could not be completed."

var directEpoch = time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)

type directSession struct {
	t        *testing.T
	state    domain.RunState
	registry domain.StubRegistry
	runID    string
	now      time.Time
	records  []domain.LogRecord
	stops    int
}

func newDirectSession(t *testing.T, registry domain.StubRegistry) *directSession {
	t.Helper()
	return &directSession{
		t:        t,
		state:    baseState(),
		registry: registry,
		now:      directEpoch,
	}
}

func agentID(name string) domain.CollaboratorIdentity {
	return domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: name}
}

func directStub(name string, invocation int, response string) domain.Stub {
	return domain.Stub{
		Match:    domain.StubMatch{Identity: agentID(name), Invocation: invocation},
		Response: json.RawMessage(response),
	}
}

func directRegistry(stubs ...domain.Stub) domain.StubRegistry {
	return domain.StubRegistry{
		SchemaVersion: 1,
		TestID:        "example",
		OnUnmatched:   domain.UnmatchedHalt,
		Stubs:         stubs,
	}
}

// decide runs one call one second after the previous one and applies its delta.
func (s *directSession) decide(call domain.InterceptedCall) intercept.Decision {
	s.t.Helper()
	s.now = s.now.Add(time.Second)
	d, err := intercept.Decide(intercept.Input{
		Call:     call,
		State:    s.state,
		Registry: s.registry,
		Now:      s.now,
		RunID:    s.runID,
	})
	if err != nil {
		s.t.Fatalf("Decide(%s): %v", call.Phase, err)
	}
	s.state = s.state.Apply(d.Delta)
	s.records = append(s.records, d.Records...)
	if d.TerminateSubject {
		s.stops++
	}
	return d
}

func (s *directSession) pre(name, token string) intercept.Decision {
	s.t.Helper()
	return s.decide(domain.InterceptedCall{
		Phase:    domain.PhasePre,
		Identity: agentID(name),
		Message: domain.TaskMessage{
			AgentInstanceID: name + "#1",
			TaskDescription: "do work",
			Raw:             "raw payload text",
			Extraction:      domain.ExtractionParsed,
		},
		CorrelationToken: token,
	})
}

func (s *directSession) release(token string) intercept.Decision {
	s.t.Helper()
	return s.decide(domain.InterceptedCall{Phase: domain.PhaseRelease, CorrelationToken: token})
}

func (s *directSession) fail(token string) intercept.Decision {
	s.t.Helper()
	return s.decide(domain.InterceptedCall{Phase: domain.PhaseDispatchFailed, CorrelationToken: token})
}

func (s *directSession) tracked(token string) domain.TrackedDispatch {
	s.t.Helper()
	for _, d := range s.state.Dispatches {
		if d.CorrelationToken == token {
			return d
		}
	}
	s.t.Fatalf("no tracked dispatch for token %q in %+v", token, s.state.Dispatches)
	return domain.TrackedDispatch{}
}

// ends returns every end record of the session, keyed by correlation token.
func (s *directSession) ends() map[string][]domain.LogRecord {
	out := map[string][]domain.LogRecord{}
	for _, r := range s.records {
		if r.Kind == domain.RecordEnd {
			out[r.CorrelationToken] = append(out[r.CorrelationToken], r)
		}
	}
	return out
}

func (s *directSession) countEvents(event domain.RunEventKind) int {
	n := 0
	for _, r := range s.records {
		if r.Event == event {
			n++
		}
	}
	return n
}

// onlyEnd fails unless exactly one end record exists for token.
func (s *directSession) onlyEnd(token string) domain.LogRecord {
	s.t.Helper()
	recs := s.ends()[token]
	if len(recs) != 1 {
		s.t.Fatalf("end records for %q = %d, want exactly 1", token, len(recs))
	}
	return recs[0]
}

func assertDelivered(t *testing.T, d intercept.Decision, reply string) {
	t.Helper()
	if d.Outcome.Kind != domain.OutcomeDeliver {
		t.Fatalf("outcome = %q (halt reason %q), want %q", d.Outcome.Kind, d.Outcome.HaltReason, domain.OutcomeDeliver)
	}
	if d.Outcome.Reply != reply {
		t.Errorf("reply = %q, want %q", d.Outcome.Reply, reply)
	}
}

func assertHalted(t *testing.T, d intercept.Decision, reason domain.HaltReason) {
	t.Helper()
	if d.Outcome.Kind != domain.OutcomeHalt || d.Outcome.HaltReason != reason {
		t.Fatalf("outcome = %q/%q, want halt/%q", d.Outcome.Kind, d.Outcome.HaltReason, reason)
	}
}

func assertNoTestVocabulary(t *testing.T, message string) {
	t.Helper()
	lower := strings.ToLower(message)
	for _, word := range []string{"test", "stub", "mock", "fake", "fixture"} {
		if strings.Contains(lower, word) {
			t.Errorf("message %q contains %q", message, word)
		}
	}
}
