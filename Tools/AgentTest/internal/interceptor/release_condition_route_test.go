package interceptor_test

// A held reply through the shell: the condition is carried between the
// separate interceptions of the pre and release calls.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

func TestDirectRoute_ReplyIsHeldUntilTheAwaitedDispatchStarts(t *testing.T) {
	const reply = `{"n":"held"}`
	held := shellStub("reviewer", 1, reply)
	held.ReleaseWhen = &domain.ReleaseCondition{
		Event: domain.ReleaseOnStarted,
		Dispatches: []domain.DispatchSelector{{
			Identity: workerIdentity("worker"),
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{"billing.md"}},
		}},
	}
	h := newDirectHarness(t, baseState(), shellRegistry(held, shellStub("worker", 1, `{"n":"awaited"}`)))

	preCall(t, h.Config, "reviewer", "held")
	early := releaseCall(t, h.Config, "held")
	runInto(h.Config, domain.PhasePre, encodePreWriting(t, "w", "billing.md"), &hookWriter{})
	released := releaseCall(t, h.Config, "held")

	if early.Kind != "wait" || early.Reply != "" {
		t.Errorf("release before the awaited dispatch = %+v, want wait", early)
	}
	if released.Kind != "deliver" || released.Reply != reply {
		t.Errorf("release after the awaited dispatch = %+v, want deliver of %q", released, reply)
	}
}

func TestDirectRoute_TimePassingNeverReleasesAHeldReply(t *testing.T) {
	held := shellStub("reviewer", 1, `{"n":"held"}`)
	held.ReleaseWhen = &domain.ReleaseCondition{
		Event: domain.ReleaseOnStarted,
		Dispatches: []domain.DispatchSelector{{
			Identity: workerIdentity("worker"),
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{"billing.md"}},
		}},
	}
	h := newDirectHarness(t, baseState(), shellRegistry(held, shellStub("worker", 1, `{"n":"awaited"}`)))
	preCall(t, h.Config, "reviewer", "held")

	h.Clock.Advance(24 * time.Hour)
	late := releaseCall(t, h.Config, "held")

	if late.Kind != "wait" || late.Reply != "" {
		t.Errorf("release a day later with the condition unmet = %+v, want wait", late)
	}
}

func TestDirectRoute_ReplyIsHeldUntilEveryAwaitedDispatchStarts(t *testing.T) {
	const reply = `{"n":"held"}`
	writing := func(artifact string) domain.DispatchSelector {
		return domain.DispatchSelector{
			Identity: workerIdentity("worker"),
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{artifact}},
		}
	}
	orders := map[string][2]string{
		"first declared arrives first": {"billing.md", "search.md"},
		"first declared arrives last":  {"search.md", "billing.md"},
	}
	for name, arrivals := range orders {
		t.Run(name, func(t *testing.T) {
			held := shellStub("reviewer", 1, reply)
			held.ReleaseWhen = &domain.ReleaseCondition{
				Event:      domain.ReleaseOnStarted,
				Dispatches: []domain.DispatchSelector{writing("billing.md"), writing("search.md")},
			}
			h := newDirectHarness(t, baseState(), shellRegistry(held,
				shellStub("worker", 1, `{"n":"first"}`), shellStub("worker", 2, `{"n":"second"}`)))

			preCall(t, h.Config, "reviewer", "held")
			runInto(h.Config, domain.PhasePre, encodePreWriting(t, "1", arrivals[0]), &hookWriter{})
			early := releaseCall(t, h.Config, "held")
			runInto(h.Config, domain.PhasePre, encodePreWriting(t, "2", arrivals[1]), &hookWriter{})
			released := releaseCall(t, h.Config, "held")

			if early.Kind != "wait" || early.Reply != "" {
				t.Errorf("release with one dispatch missing = %+v, want wait", early)
			}
			if released.Kind != "deliver" || released.Reply != reply {
				t.Errorf("release after both dispatches = %+v, want deliver of %q", released, reply)
			}
		})
	}
}
