package intercept_test

// Stub choice by artifact on the direct delivery path, the ambiguous dispatch,
// and the dispatch ID placeholder in replies.

import (
	"encoding/json"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/intercept"
	"mosaic-agent-test/internal/stubmatch"
)

func artifactStub(name string, invocation int, response string, outputs ...string) domain.Stub {
	stub := directStub(name, invocation, response)
	stub.Match.Artifact = domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: outputs}
	return stub
}

// preWith dispatches name with the given ID and output artifacts.
func (s *directSession) preWith(name, token, instanceID string, outputs ...string) intercept.Decision {
	s.t.Helper()
	return s.decide(domain.InterceptedCall{
		Phase:    domain.PhasePre,
		Identity: agentID(name),
		Message: domain.TaskMessage{
			AgentInstanceID: instanceID,
			TaskDescription: "do work",
			OutputArtifacts: outputs,
			Extraction:      domain.ExtractionParsed,
		},
		CorrelationToken: token,
	})
}

func (s *directSession) replyOf(token string) string {
	s.t.Helper()
	d := s.release(token)
	if d.Outcome.Kind != domain.OutcomeDeliver {
		s.t.Fatalf("release %s = %q/%q, want deliver", token, d.Outcome.Kind, d.Outcome.HaltReason)
	}
	return d.Outcome.Reply
}

func TestDecideDirect_TwoAreasInEitherOrder_EachGetsItsOwnReplyAndFiles(t *testing.T) {
	for _, order := range [][]string{{"Billing", "Catalog"}, {"Catalog", "Billing"}} {
		t.Run(strings.Join(order, " then "), func(t *testing.T) {
			var stubs []domain.Stub
			for _, area := range []string{"Billing", "Catalog"} {
				stub := artifactStub("planner", 1, `"`+area+`"`, area+"/Plan.md")
				stub.SideEffects = []domain.FileEffect{{Path: area + "/Plan.md", Content: area}}
				stubs = append(stubs, stub)
			}
			s := newDirectSession(t, directRegistry(stubs...))

			for _, area := range order {
				d := s.preWith("planner", area, "planner#1", area+"/Plan.md")

				if len(d.SideEffects) != 1 || d.SideEffects[0].Content != area {
					t.Errorf("%s files = %+v, want its own", area, d.SideEffects)
				}
				if got := s.replyOf(area); got != `"`+area+`"` {
					t.Errorf("%s reply = %s", area, got)
				}
			}
		})
	}
}

func TestDecideDirect_SecondCallForOneArea_GetsItsSecondStub(t *testing.T) {
	s := newDirectSession(t, directRegistry(
		artifactStub("planner", 1, `"billing-1"`, "Orchestration-r1/Billing/Plan.md"),
		artifactStub("planner", 2, `"billing-2"`, "Orchestration-r1/Billing/Plan.md"),
		artifactStub("planner", 1, `"catalog-1"`, "Orchestration-r1/Catalog/Plan.md"),
	))
	s.runID = "r1"

	s.preWith("planner", "a", "planner#1", "Billing/Plan.md")
	s.preWith("planner", "b", "planner#2", "Catalog/Plan.md")
	s.preWith("planner", "c", "planner#3", "Billing/Plan.md")

	if got := s.replyOf("c"); got != `"billing-2"` {
		t.Errorf("reply = %s, want the second Billing stub", got)
	}
}

func TestDecideDirect_RefusedEarlierDispatchCountsForAnArtifactStub(t *testing.T) {
	s := newDirectSession(t, directRegistry(
		artifactStub("planner", 2, `"billing-2"`, "Billing/Plan.md"),
	))

	assertHalted(t, s.preWith("planner", "a", "planner#1", "Billing/Plan.md"), domain.HaltUnmatched)
	// Another area in between keeps the agent's overall call number apart from
	// the number of Billing dispatches.
	s.preWith("planner", "b", "planner#2", "Catalog/Plan.md")
	s.preWith("planner", "c", "planner#3", "Billing/Plan.md")

	if got := s.replyOf("c"); got != `"billing-2"` {
		t.Errorf("reply = %s, want the second Billing stub", got)
	}
}

func TestDecideDirect_EquallyFittingStubs_RefuseAsAnInfrastructureFault(t *testing.T) {
	first := artifactStub("planner", 1, `"first"`, "Billing/Plan.md")
	first.SideEffects = []domain.FileEffect{{Path: "first.md", Content: "x"}}
	second := artifactStub("planner", 1, `"second"`, "Billing/Plan.md", "Plan.md")
	registry := directRegistry(first, second, directStub("planner", 1, `"general"`))
	registry.OnUnmatched = domain.UnmatchedGenericResponse
	registry.GenericResponse = json.RawMessage(`"generic"`)
	s := newDirectSession(t, registry)

	d := s.preWith("planner", "a", "planner#1", "Billing/Plan.md")

	assertHalted(t, d, domain.HaltInfrastructure)
	if d.Outcome.Message != directNeutralMessage {
		t.Errorf("message = %q, want the neutral refusal", d.Outcome.Message)
	}
	if len(d.SideEffects) != 0 {
		t.Errorf("side effects = %+v, want none", d.SideEffects)
	}
	if got := s.tracked("a"); got.Seq != 1 || got.State != domain.DispatchRefused {
		t.Errorf("tracked = %+v, want dispatch 1 refused", got)
	}
	if n := s.countEvents(domain.RunEventInfrastructureFault); n != 1 {
		t.Fatalf("infrastructure faults = %d, want 1", n)
	}
	if n := s.countEvents(domain.RunEventUnmatchedInvocation); n != 0 {
		t.Errorf("unmatched events = %d, want the orchestrator not blamed", n)
	}
	cause := faultCause(s.records)
	for _, stub := range []domain.Stub{first, second} {
		if label := stubmatch.Label(stub); !strings.Contains(cause, label) {
			t.Errorf("fault cause %q does not name %q", cause, label)
		}
	}
}

func faultCause(records []domain.LogRecord) string {
	for _, r := range records {
		if r.Event == domain.RunEventInfrastructureFault {
			return r.Detail
		}
	}
	return ""
}

func TestDecideDirect_UnreadableMessage_FitsNoArtifactStubAndIsReported(t *testing.T) {
	degraded := func(s *directSession) intercept.Decision {
		return s.decide(domain.InterceptedCall{
			Phase:    domain.PhasePre,
			Identity: agentID("planner"),
			Message: domain.TaskMessage{
				OutputArtifacts: []string{"Billing/Plan.md"},
				Extraction:      domain.ExtractionDegraded,
			},
			CorrelationToken: "a",
		})
	}
	stub := artifactStub("planner", 1, `"billing"`, "Billing/Plan.md")

	t.Run("general stub answers", func(t *testing.T) {
		s := newDirectSession(t, directRegistry(stub, directStub("planner", 1, `"general"`)))

		degraded(s)

		if got := s.replyOf("a"); got != `"general"` {
			t.Errorf("reply = %s, want the general stub", got)
		}
		assertExtractionReported(t, s.records)
	})

	t.Run("no general stub refuses", func(t *testing.T) {
		s := newDirectSession(t, directRegistry(stub))

		assertHalted(t, degraded(s), domain.HaltUnmatched)
		assertExtractionReported(t, s.records)
	})
}

func assertExtractionReported(t *testing.T, records []domain.LogRecord) {
	t.Helper()
	for _, r := range records {
		if r.Kind == domain.RecordError && r.Seq == 1 {
			return
		}
	}
	t.Errorf("no error record for the unreadable message in %+v", records)
}

func TestDecideDirect_DispatchIDAndRunIDAreReplacedInTheReply(t *testing.T) {
	const authored = `{"agent_instance_id":"{agent_instance_id}","run_id":"{run_id}"}`
	cases := []struct {
		name     string
		registry domain.StubRegistry
	}{
		{name: "general stub", registry: directRegistry(directStub("planner", 1, authored))},
		{name: "artifact stub", registry: directRegistry(artifactStub("planner", 1, authored, "Plan.md"))},
		{name: "generic response", registry: domain.StubRegistry{
			SchemaVersion:   1,
			TestID:          "example",
			OnUnmatched:     domain.UnmatchedGenericResponse,
			GenericResponse: json.RawMessage(authored),
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newDirectSession(t, tc.registry)
			s.runID = "r1"

			s.preWith("planner", "a", "planner#7", "Plan.md")

			want := `{"agent_instance_id":"planner#7","run_id":"r1"}`
			if got := s.replyOf("a"); got != want {
				t.Errorf("reply = %s, want %s", got, want)
			}
		})
	}
}

func TestDecideDirect_DispatchIDIsEscapedInTheReply(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("planner", 1, `{"id":"{agent_instance_id}"}`)))

	s.preWith("planner", "a", `planner"#\1`)
	reply := s.replyOf("a")

	var decoded map[string]string
	if err := json.Unmarshal([]byte(reply), &decoded); err != nil {
		t.Fatalf("reply %q is not valid JSON: %v", reply, err)
	}
	if decoded["id"] != `planner"#\1` {
		t.Errorf("id = %q, want the ID as sent", decoded["id"])
	}
}

func TestDecideDirect_DispatchWithoutAnID_LeavesThePlaceholder(t *testing.T) {
	s := newDirectSession(t, directRegistry(directStub("planner", 1, `{"id":"{agent_instance_id}","run":"{run_id}"}`)))
	s.runID = "r1"

	s.preWith("planner", "a", "")

	if got, want := s.replyOf("a"), `{"id":"{agent_instance_id}","run":"r1"}`; got != want {
		t.Errorf("reply = %s, want %s", got, want)
	}
}
