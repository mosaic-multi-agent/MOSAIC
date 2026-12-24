package interceptor_test

// A held reply through the shell: the condition is carried between the
// separate interceptions of the pre and release calls.

import (
	"testing"

	"mosaic-agent-test/internal/domain"
)

func TestDirectRoute_ReplyIsHeldUntilTheAwaitedDispatchStarts(t *testing.T) {
	const reply = `{"n":"held"}`
	held := shellStub("reviewer", 1, reply)
	held.ReleaseWhen = &domain.ReleaseCondition{
		Event: domain.ReleaseOnStarted,
		Dispatch: domain.DispatchSelector{
			Identity: workerIdentity("worker"),
			Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{"billing.md"}},
		},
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
