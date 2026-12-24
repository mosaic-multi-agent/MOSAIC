package interceptor_test

// Fail-closed tests for the direct delivery path: failures at acceptance and
// at delivery, calls that stay neutral, and the fault record itself.

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
)

func acceptedHarness(t *testing.T) testHarness {
	t.Helper()
	h := newDirectHarness(t, baseState(), shellRegistry(shellStub("worker", 1, `"ok"`)))
	if got := preCall(t, h.Config, "worker", "a"); got.Kind != "accept" {
		t.Fatalf("pre = %+v, want accept", got)
	}
	return h
}

// refusedRelease runs one release call and checks it is refused without the
// reply.
func refusedRelease(t *testing.T, cfg interceptor.Config, r *outcomeRecorder, token string) {
	t.Helper()
	var out bytes.Buffer
	cfg.Phase = domain.PhaseRelease
	code := runInto(cfg, domain.PhaseRelease, tokenPayload(token), &out)
	assertRefusal(t, r, out.Bytes(), code)
}

func TestRun_ReleaseFailure_UnreadableStateRefusesDelivery(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	if err := os.WriteFile(filepath.Join(h.ControlDir, domain.StateFileName), []byte("{broken"), 0o644); err != nil {
		t.Fatalf("corrupting state: %v", err)
	}

	refusedRelease(t, h.Config, adapter, "a")

	assertFault(t, h.Log, "corrupt")
}

func TestRun_ReleaseFailure_LogWriteFailureRefusesDelivery(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	h.Config.Log = &failingLog{Log: h.Log, failures: 1}

	refusedRelease(t, h.Config, adapter, "a")

	assertFault(t, h.Log, "planted append failure")
}

// A log that stays unwritable loses the fault record, but not the refusal.
func TestRun_Failure_UnwritableLogStillRefusesTheDispatch(t *testing.T) {
	h := newHarness(t, baseState(), shellRegistry(shellStub("worker", 1, `"ok"`)))
	adapter := record(&h)
	h.Config.Log = &failingLog{Log: h.Log, failures: math.MaxInt}

	reply, exitCode, _ := run(t, h.Config, domain.PhasePre,
		encodePre(t, workerIdentity("worker"), "corr-1", "worker#1", "do work"))

	assertRefusal(t, adapter, reply, exitCode)
}

func TestRun_ReleaseFailure_UnwritableLogStillRefusesDelivery(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	h.Config.Log = &failingLog{Log: h.Log, failures: math.MaxInt}

	refusedRelease(t, h.Config, adapter, "a")
}

func TestRun_ReleaseFailure_ReplyThatCannotBeTranslatedRefusesAndNamesTheDispatch(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	adapter.failOn = domain.OutcomeDeliver

	refusedRelease(t, h.Config, adapter, "a")

	fault := assertFault(t, h.Log, "planted translation failure")
	if fault.CorrelationToken != "a" {
		t.Errorf("fault token = %q, want %q", fault.CorrelationToken, "a")
	}
}

type panickingStore struct{ runstate.Store }

func (panickingStore) Update(func(domain.RunState) (domain.RunState, error)) (runstate.UpdateResult, error) {
	panic("simulated panic while updating state")
}

func TestRun_ReleaseFailure_PanicRefusesDelivery(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	h.Config.State = panickingStore{h.Config.State}

	refusedRelease(t, h.Config, adapter, "a")

	assertFault(t, h.Log, "panic")
}

func TestRun_ReleaseFailure_UnreadablePayloadRefuses(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)

	var out bytes.Buffer
	code := runInto(h.Config, domain.PhaseRelease, []byte("not json {{{"), &out)

	assertRefusal(t, adapter, out.Bytes(), code)
	assertFault(t, h.Log)
}

func TestRun_ReleaseFailure_SetupFaultRefusesAWaitingDispatch(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)
	h.Config.SetupErr = errors.New("parallel groups unreadable: planted")

	refusedRelease(t, h.Config, adapter, "a")

	assertFault(t, h.Log, "parallel groups unreadable: planted")
	if ends := endsByToken(t, h); len(ends["a"]) != 0 {
		t.Errorf("end records = %+v, want none: nothing was delivered", ends["a"])
	}
}

func TestRun_ReleaseOfAnUnknownDispatchRefusesAndRecordsTheFault(t *testing.T) {
	h := acceptedHarness(t)
	adapter := record(&h)

	refusedRelease(t, h.Config, adapter, "never-recorded")

	fault := assertFault(t, h.Log)
	if fault.CorrelationToken != "never-recorded" {
		t.Errorf("fault token = %q, want %q", fault.CorrelationToken, "never-recorded")
	}
}

func TestRun_AcceptFailure_DispatchWhoseFilesCannotBeCreatedIsNeverDelivered(t *testing.T) {
	stub := shellStub("worker", 1, `"ok"`)
	stub.SideEffects = []domain.FileEffect{{Path: "../escape.txt", Content: "x"}}
	h := newDirectHarness(t, baseState(), shellRegistry(stub))
	adapter := record(&h)

	reply, code, _ := run(t, h.Config, domain.PhasePre,
		encodePre(t, workerIdentity("worker"), "a", "worker#1", "do work"))

	assertRefusal(t, adapter, reply, code)
	fault := assertFault(t, h.Log, "escape")
	if fault.CorrelationToken != "a" || fault.Seq != 1 {
		t.Errorf("fault token, seq = %q, %d, want %q, 1", fault.CorrelationToken, fault.Seq, "a")
	}
	state := readState(t, h.Store)
	if len(state.Dispatches) != 1 || state.Dispatches[0].State != domain.DispatchRefused {
		t.Errorf("Dispatches = %+v, want one refused dispatch", state.Dispatches)
	}
	if got := releaseCall(t, h.Config, "a"); got.Kind != "halt" || got.Reply != "" {
		t.Errorf("release = %+v, want a refusal without the reply", got)
	}
}

// Calls that cannot reach a real subagent stay neutral when they fail. A failed
// dispatch-failed call also records the fault, because the dispatch it reports
// would otherwise stay open unnoticed; calls that only observe record no fault,
// but leave an error record as evidence.
func TestRun_Failure_DispatchFailedAndObservationCallsStayNeutral(t *testing.T) {
	unreadablePayload := []byte("{{{")
	setupFault := func(_ *testing.T, h *testHarness) { h.Config.SetupErr = errors.New("planted setup fault") }
	corruptState := func(t *testing.T, h *testHarness) {
		if err := os.WriteFile(filepath.Join(h.ControlDir, domain.StateFileName), []byte("{broken"), 0o644); err != nil {
			t.Fatalf("corrupting state: %v", err)
		}
	}
	failingAppend := func(_ *testing.T, h *testHarness) { h.Config.Log = &failingLog{Log: h.Log, failures: 1} }

	cases := []struct {
		name    string
		phase   domain.InterceptionPhase
		payload []byte
		plant   func(*testing.T, *testHarness)
		cause   string // empty when no fault may be recorded
	}{
		{"dispatch failed, unreadable payload", domain.PhaseDispatchFailed, unreadablePayload, nil, "payload"},
		{"dispatch failed, setup fault", domain.PhaseDispatchFailed, tokenPayload("a"), setupFault, "planted setup fault"},
		{"dispatch failed, unreadable state", domain.PhaseDispatchFailed, tokenPayload("a"), corruptState, "corrupt"},
		{"dispatch failed, log write failure", domain.PhaseDispatchFailed, tokenPayload("a"), failingAppend, "planted append failure"},
		{"post, unreadable payload", domain.PhasePost, unreadablePayload, nil, ""},
		{"completion, setup fault", domain.PhaseCompletion, unreadablePayload, setupFault, ""},
		{"agent start, unreadable payload", domain.PhaseAgentStart, unreadablePayload, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := acceptedHarness(t)
			log := h.Log
			if tc.plant != nil {
				tc.plant(t, &h)
			}

			var out bytes.Buffer
			code := runInto(h.Config, tc.phase, tc.payload, &out)

			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			if got := decodeReply(t, out.Bytes()); got.Kind != "passthrough" {
				t.Errorf("reply Kind = %q, want passthrough", got.Kind)
			}
			if tc.cause != "" {
				assertFault(t, log, tc.cause)
				return
			}
			if faults := faultRecords(t, log); len(faults) != 0 {
				t.Errorf("faults = %+v, want none", faults)
			}
			assertErrorRecord(t, log)
		})
	}
}

// assertErrorRecord requires an error record that says what went wrong.
func assertErrorRecord(t *testing.T, log invlog.Log) {
	t.Helper()
	for _, r := range readLog(t, log) {
		if r.Kind == domain.RecordError && r.Detail != "" {
			return
		}
	}
	t.Errorf("log holds no error record with a detail")
}

func TestRecordFault_AppendsOneFaultRecordNeedingOnlyTheControlDirectory(t *testing.T) {
	_, controlDir := newSandboxDirs(t)
	now := time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC)

	err := interceptor.RecordFault(controlDir, now, domain.InfrastructureFault{
		CorrelationToken: "tok-1", Seq: 3, Cause: "stub file could not be created",
	})

	if err != nil {
		t.Fatalf("RecordFault: %v", err)
	}
	log := invlog.NewLog(domain.Sandbox{ControlDir: controlDir}.InvocationLogPath())
	got := assertFault(t, log)
	if got.Detail != "stub file could not be created" || got.CorrelationToken != "tok-1" || got.Seq != 3 || !got.Timestamp.Equal(now) {
		t.Errorf("fault record = %+v, want the cause, token, number and time given", got)
	}
}

func trimmed(b []byte) []byte { return bytes.TrimSpace(b) }
