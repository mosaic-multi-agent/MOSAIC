package interceptor_test

// The shell serving accept, release and dispatch-failed calls, each as a
// separate short interception over shared run state and log.

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

const shellReply = `{"status_code":"SUCCESS","note":"<a&b>"}`

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestDirectRoute_AcceptThenReleaseDeliversTheExactReplyAndOneEnd(t *testing.T) {
	h := newDirectHarness(t, baseState(), shellRegistry(shellStub("worker", 1, shellReply)))

	if got := preCall(t, h.Config, "worker", "a"); got.Kind != "accept" {
		t.Fatalf("pre = %+v, want accept", got)
	}
	h.Clock.Advance(3 * time.Second)
	got := releaseCall(t, h.Config, "a")
	again := releaseCall(t, h.Config, "a")

	if got.Kind != "deliver" || got.Reply != shellReply {
		t.Errorf("release = %+v, want deliver of %q", got, shellReply)
	}
	if again != got {
		t.Errorf("repeated release = %+v, want %+v", again, got)
	}
	ends := endsByToken(t, h)["a"]
	if len(ends) != 1 {
		t.Fatalf("end records = %d, want 1", len(ends))
	}
	if ends[0].Finish != domain.FinishDelivered || ends[0].Reply == nil || *ends[0].Reply != shellReply {
		t.Errorf("end = %+v, want delivered with the reply", ends[0])
	}
	dispatches := readState(t, h.Store).Dispatches
	if len(dispatches) != 1 || dispatches[0].State != domain.DispatchDelivered {
		t.Fatalf("dispatches = %+v, want one delivered", dispatches)
	}
	if d := dispatches[0].FinishedAt.Sub(dispatches[0].StartedAt); d != 3*time.Second {
		t.Errorf("duration = %v, want 3s", d)
	}
}

func TestDirectRoute_DeclaredFilesExistWhenTheDispatchIsAccepted(t *testing.T) {
	stub := shellStub("worker", 1, shellReply)
	stub.SideEffects = []domain.FileEffect{{Path: "out/{run_id}.md", Content: "body"}}
	h := newDirectHarness(t, baseState(), shellRegistry(stub))
	h.Config.RunID = "run-42"
	effect := filepath.Join(h.SubjectDir, "out", "run-42.md")
	existedAtAnswer := false
	out := &hookWriter{onWrite: func() { existedAtAnswer = fileExists(effect) }}

	runInto(h.Config, domain.PhasePre, encodePre(t, workerIdentity("worker"), "a", "worker#1", "do work"), out)

	if !existedAtAnswer {
		t.Errorf("declared file did not exist when the accept answer was written")
	}
	if got := releaseCall(t, h.Config, "a"); got.Kind != "deliver" {
		t.Errorf("release = %+v, want deliver", got)
	}
}

func TestDirectRoute_StateAndLogAreWrittenBeforeTheReplyAndTheStopAfterIt(t *testing.T) {
	state := baseState()
	state.EarlyExitThreshold = 1
	h := newDirectHarness(t, state, shellRegistry(shellStub("worker", 1, shellReply)))
	sentinel := filepath.Join(h.ControlDir, domain.EarlyExitSentinelName)
	preCall(t, h.Config, "worker", "a")
	if fileExists(sentinel) {
		t.Fatalf("accepting the Nth dispatch stopped the run")
	}
	var endsAtAnswer, sentinelAtAnswer = 0, false
	var dispatchesAtAnswer []domain.TrackedDispatch
	out := &hookWriter{onWrite: func() {
		endsAtAnswer = len(endsByToken(t, h)["a"])
		sentinelAtAnswer = fileExists(sentinel)
		dispatchesAtAnswer = readState(t, h.Store).Dispatches
	}}

	runInto(h.Config, domain.PhaseRelease, tokenPayload("a"), out)

	if len(dispatchesAtAnswer) != 1 || dispatchesAtAnswer[0].State != domain.DispatchDelivered {
		t.Errorf("dispatches when the reply was written = %+v, want one delivered", dispatchesAtAnswer)
	}
	if endsAtAnswer != 1 {
		t.Errorf("end records when the reply was written = %d, want 1", endsAtAnswer)
	}
	if sentinelAtAnswer {
		t.Errorf("stop signal was written before the reply")
	}
	if !fileExists(sentinel) {
		t.Errorf("delivering the Nth reply did not stop the run")
	}
}

func TestDirectRoute_AfterAStopOnlyNewDispatchesAreHaltedOnEntry(t *testing.T) {
	h := newDirectHarness(t, waitingState("delivered", "waiting", "failing"),
		shellRegistry(shellStub("worker", 1, shellReply)))
	releaseCall(t, h.Config, "delivered")
	markStopped(t, h)

	again := releaseCall(t, h.Config, "delivered")
	waiting := releaseCall(t, h.Config, "waiting")
	call(t, h.Config, domain.PhaseDispatchFailed, tokenPayload("failing"))
	refused := preCall(t, h.Config, "worker", "late")

	if again.Kind != "deliver" || again.Reply != `"held"` {
		t.Errorf("delivered dispatch = %+v, want redelivery", again)
	}
	if waiting.Kind != "wait" {
		t.Errorf("waiting dispatch = %+v, want wait", waiting)
	}
	if ends := endsByToken(t, h)["failing"]; len(ends) != 1 || ends[0].Finish != domain.FinishHarnessFailed {
		t.Errorf("dispatch-failed did not reach the core: %+v", ends)
	}
	if refused.Kind != "halt" {
		t.Errorf("new dispatch = %+v, want halt", refused)
	}
	if dispatches := readState(t, h.Store).Dispatches; len(dispatches) != 3 {
		t.Errorf("dispatches = %+v, want the late call not numbered", dispatches)
	}
	for _, r := range readLog(t, h.Log) {
		if r.Kind == domain.RecordStart && r.CorrelationToken == "late" {
			t.Errorf("late call has a start record: %+v", r)
		}
	}
}

func TestDirectRoute_AfterAStopTheHarnessOwnEventsAreNotHalted(t *testing.T) {
	h := newDirectHarness(t, waitingState("delivered", "waiting"), shellRegistry())
	releaseCall(t, h.Config, "delivered")
	markStopped(t, h)
	completion := []byte(`{"phase":"completion","tool":"Task","agent":"worker","agent_id":"agent-1"}`)
	events := []struct {
		name   string
		phase  domain.InterceptionPhase
		native []byte
	}{
		{"agent start", domain.PhaseAgentStart, encodeAgentStart(t, "agent-1")},
		{"post of the delivered dispatch", domain.PhasePost, encodePost(t, workerIdentity("worker"), "delivered")},
		{"post of the waiting dispatch", domain.PhasePost, encodePost(t, workerIdentity("worker"), "waiting")},
		{"completion", domain.PhaseCompletion, completion},
	}

	for _, event := range events {
		if got := call(t, h.Config, event.phase, event.native); got.Kind != "passthrough" {
			t.Errorf("%s = %+v, want passthrough", event.name, got)
		}
	}

	ends := endsByToken(t, h)
	if len(ends) != 1 || len(ends["delivered"]) != 1 {
		t.Errorf("end records = %+v, want only the one of the delivery", ends)
	}
}

func TestDirectRoute_WaitHoldDelaysOnlyTheWaitingAnswer(t *testing.T) {
	const hold = 2 * time.Second
	state := waitingState("held", "other")
	state.Dispatches[1].State = domain.DispatchDelivered
	state.EarlyExitTriggered = true
	h := newDirectHarness(t, state, shellRegistry())
	holding := h.Config
	holding.WaitHold = hold

	start := time.Now()
	var answeredAfter time.Duration
	var held directWire
	done := make(chan struct{})
	go func() {
		defer close(done)
		held = releaseCall(t, holding, "held")
		answeredAfter = time.Since(start)
	}()
	time.Sleep(200 * time.Millisecond)
	otherStart := time.Now()
	other := releaseCall(t, holding, "other")
	otherTook := time.Since(otherStart)
	<-done

	if held.Kind != "wait" || answeredAfter < hold {
		t.Errorf("held answer = %q after %v, want wait after at least %v", held.Kind, answeredAfter, hold)
	}
	if other.Kind != "deliver" || otherTook >= time.Second {
		t.Errorf("other call = %q after %v, want deliver without being held or blocked", other.Kind, otherTook)
	}
}

func TestDirectRoute_TwelveWaitingDispatchesPolledAtOnceEachGetTheirOwnReply(t *testing.T) {
	const n = 12
	stubs := shellRegistry()
	for i := 1; i <= n; i++ {
		stubs.Stubs = append(stubs.Stubs, shellStub("worker", i, fmt.Sprintf(`"reply %d"`, i)))
	}
	h := newDirectHarness(t, baseState(), stubs)
	for i := 1; i <= n; i++ {
		preCall(t, h.Config, "worker", fmt.Sprintf("t%d", i))
	}

	got := make([]directWire, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i] = releaseCall(t, h.Config, fmt.Sprintf("t%d", i+1))
		}()
	}
	wg.Wait()

	ends := endsByToken(t, h)
	for i := range n {
		token, want := fmt.Sprintf("t%d", i+1), fmt.Sprintf(`"reply %d"`, i+1)
		if got[i].Kind != "deliver" || got[i].Reply != want {
			t.Errorf("%s = %+v, want deliver of %s", token, got[i], want)
		}
		if len(ends[token]) != 1 || ends[token][0].Seq != i+1 {
			t.Errorf("%s end records = %+v, want one with seq %d", token, ends[token], i+1)
		}
	}
}
