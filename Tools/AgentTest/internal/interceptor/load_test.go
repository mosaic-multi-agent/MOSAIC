package interceptor_test

// Real interceptor processes under load: several runs, each with five
// held replies being polled while further dispatches start among them. While
// those calls are under way the test holds each run's lock itself for a while,
// as a slow but living holder does, so that they certainly have to wait long.
// No call may be refused for the lock, no reply may be delivered before its
// condition is met, and no update may be lost.
//
// By default the load is these processes and the held lock. An additional CPU
// overload, one spinning process per core, is opt-in through cpuOverloadEnv
// (`task test:load`): `go test ./...` runs other packages at the same time, and
// their timing tests fail when this package takes every core.
//
// Only outcomes are checked, never durations; the time limits here just stop a
// broken build from hanging.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/harness/fake"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
	"mosaic-agent-test/internal/sideeffects"
)

const (
	helperHeld = "held"
	helperBurn = "burn"

	// cpuOverloadEnv set to "1" adds the CPU overload to the load test.
	cpuOverloadEnv = "AGENTTEST_CPU_OVERLOAD"

	loadRuns      = 3
	loadHeld      = 5
	loadUnrelated = 4
	loadTestID    = "load-example"
	loadWaitHold  = 500 * time.Millisecond
	loadLimit     = 90 * time.Second

	// lockStall is how long the test holds a run's lock: longer than a
	// process gave up after when the lock was first introduced (5s), and well
	// below the longest wait a call is allowed now.
	lockStall = 7 * time.Second
	// overloadFor bounds the CPU overload, so that it covers the stall and the
	// calls queued behind it and no burner outlives the test for long.
	overloadFor = lockStall + 8*time.Second
)

// loadRegistry holds the reply of each of the five reviewers until the worker
// writing billing.md has started.
func loadRegistry() domain.StubRegistry {
	var stubs []domain.Stub
	for i := 1; i <= loadHeld; i++ {
		held := shellStub("reviewer", i, fmt.Sprintf(`"held %d"`, i))
		held.ReleaseWhen = &domain.ReleaseCondition{
			Event: domain.ReleaseOnStarted,
			Dispatches: []domain.DispatchSelector{{
				Identity: workerIdentity("worker"),
				Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{"billing.md"}},
			}},
		}
		stubs = append(stubs, held)
	}
	for i := 1; i <= loadUnrelated; i++ {
		stubs = append(stubs, shellStub("other", i, `"other"`))
	}
	stubs = append(stubs, shellStub("worker", 1, `"awaited"`))
	return shellRegistry(stubs...)
}

// runHeldHelper is one interception of the load scenario in its own process.
func runHeldHelper() {
	controlDir := os.Getenv("ICPT_CONTROL_DIR")
	resolver, err := fixtures.NewResolver(controlDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "helper: NewResolver: %v\n", err)
		os.Exit(2)
	}
	os.Exit(interceptor.Run(context.Background(), interceptor.Config{
		ControlDir: controlDir,
		SubjectDir: os.Getenv("ICPT_SUBJECT_DIR"),
		Phase:      domain.InterceptionPhase(os.Getenv("ICPT_PHASE")),
		Adapter:    directAdapter{fake.New(fake.Options{})},
		State:      runstate.NewStore(controlDir, systemClock{}),
		Log:        invlog.NewLog(filepath.Join(controlDir, domain.InvocationLogName)),
		Effects:    sideeffects.NewApplier(resolver),
		Clock:      systemClock{},
		Registry:   loadRegistry(),
		TestID:     loadTestID,
		RunNumber:  1,
		WaitHold:   loadWaitHold,
		In:         os.Stdin,
		Out:        os.Stdout,
		Diag:       os.Stderr,
	}))
}

// burnCPU keeps one core busy until the parent kills it, or overloadFor passes.
func burnCPU() {
	for start := time.Now(); time.Since(start) < overloadFor; {
	}
}

// overloadCPU starts one spinning process per core, so the interceptor
// processes have to share every core with another. It does nothing unless
// cpuOverloadEnv asks for it.
func overloadCPU(t *testing.T) {
	t.Helper()
	if os.Getenv(cpuOverloadEnv) != "1" {
		return
	}
	for range runtime.NumCPU() {
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS="+helperBurn)
		if err := cmd.Start(); err != nil {
			t.Fatalf("starting a CPU burner: %v", err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		})
	}
}

type loadRun struct {
	subjectDir, controlDir string
	awaitedStarting        atomic.Bool
	awaitedFailed          atomic.Bool
}

func newLoadRun(t *testing.T) *loadRun {
	t.Helper()
	subjectDir, controlDir := newSandboxDirs(t)
	state := baseState()
	state.TestID = loadTestID
	if err := runstate.NewStore(controlDir, systemClock{}).Initialize(state); err != nil {
		t.Fatalf("Initialize returned unexpected error: %v", err)
	}
	return &loadRun{subjectDir: subjectDir, controlDir: controlDir}
}

// call runs one interception as a real process. It is safe to use from a
// goroutine; a failure is reported and returns false.
func (r *loadRun) call(t *testing.T, phase domain.InterceptionPhase, payload []byte) (directWire, bool) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(),
		"GO_WANT_HELPER_PROCESS="+helperHeld,
		"ICPT_CONTROL_DIR="+r.controlDir,
		"ICPT_SUBJECT_DIR="+r.subjectDir,
		"ICPT_PHASE="+string(phase),
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(payload), &stdout, &stderr
	var reply directWire
	if err := cmd.Run(); err != nil {
		t.Errorf("%s: process failed: %v (stderr: %s)", phase, err, stderr.String())
		return reply, false
	}
	if err := json.Unmarshal(stdout.Bytes(), &reply); err != nil {
		t.Errorf("%s: reply %q is not JSON: %v", phase, stdout.String(), err)
		return reply, false
	}
	return reply, true
}

// dispatch starts one collaborator and reports whether it was accepted.
func (r *loadRun) dispatch(t *testing.T, token string, payload []byte) bool {
	t.Helper()
	reply, ok := r.call(t, domain.PhasePre, payload)
	if ok && reply.Kind != "accept" {
		t.Errorf("dispatch %s = %+v, want accept", token, reply)
	}
	return ok && reply.Kind == "accept"
}

// poll asks for the release of a held reply until it is delivered, or until the
// awaited dispatch has failed and it never can be.
func (r *loadRun) poll(t *testing.T, token string, deadline time.Time) {
	t.Helper()
	for time.Now().Before(deadline) {
		if r.awaitedFailed.Load() {
			return
		}
		reply, ok := r.call(t, domain.PhaseRelease, tokenPayload(token))
		switch {
		case !ok:
			return
		case reply.Kind == "deliver":
			if !r.awaitedStarting.Load() {
				t.Errorf("%s was delivered before the awaited dispatch started", token)
			}
			return
		case reply.Kind != "wait":
			t.Errorf("release %s = %+v, want wait or deliver", token, reply)
			return
		}
	}
	t.Errorf("%s was never delivered", token)
}

// stall takes the run's lock as a living holder, calls during while holding it,
// and releases it after lockStall. during must not wait for calls that need the
// lock.
func (r *loadRun) stall(t *testing.T, during func()) {
	t.Helper()
	store := runstate.NewStore(r.controlDir, systemClock{})
	_, err := store.Update(func(s domain.RunState) (domain.RunState, error) {
		during()
		time.Sleep(lockStall)
		return s, nil
	})
	if err != nil {
		t.Errorf("holding the run's lock: %v", err)
	}
}

// drive accepts the five held dispatches, then, while the run's lock is held,
// begins polling them all and starts unrelated dispatches, and finally starts
// the awaited one.
func (r *loadRun) drive(t *testing.T, held, unrelated [][]byte, awaited []byte) {
	t.Helper()
	for i, payload := range held {
		r.dispatch(t, fmt.Sprintf("held-%d", i), payload)
	}
	deadline := time.Now().Add(loadLimit)
	var polls, starts sync.WaitGroup
	r.stall(t, func() {
		for i := range held {
			polls.Add(1)
			go func() {
				defer polls.Done()
				r.poll(t, fmt.Sprintf("held-%d", i), deadline)
			}()
		}
		for i, payload := range unrelated {
			starts.Add(1)
			go func() {
				defer starts.Done()
				r.dispatch(t, fmt.Sprintf("other-%d", i), payload)
			}()
			time.Sleep(200 * time.Millisecond)
		}
	})
	starts.Wait()
	r.awaitedStarting.Store(true)
	if !r.dispatch(t, "awaited", awaited) {
		r.awaitedFailed.Store(true)
	}
	polls.Wait()
}

// assertNothingLost checks the state and the log of one finished run.
func (r *loadRun) assertNothingLost(t *testing.T) {
	t.Helper()
	state := readState(t, runstate.NewStore(r.controlDir, systemClock{}))
	const dispatches = loadHeld + loadUnrelated + 1
	if state.SequenceCounter != dispatches || len(state.Dispatches) != dispatches {
		t.Errorf("SequenceCounter = %d, Dispatches = %d, want %d of each",
			state.SequenceCounter, len(state.Dispatches), dispatches)
	}
	delivered := 0
	for _, d := range state.Dispatches {
		if d.State == domain.DispatchDelivered {
			delivered++
		}
	}
	if delivered != loadHeld {
		t.Errorf("delivered dispatches = %d, want %d", delivered, loadHeld)
	}
	log := invlog.NewLog(filepath.Join(r.controlDir, domain.InvocationLogName))
	if faults := faultRecords(t, log); len(faults) != 0 {
		t.Errorf("infrastructure faults: %+v", faults)
	}
}

func TestRun_HeldRepliesOfSeveralRunsUnderLoad_NoCallFailsAndNothingIsLost(t *testing.T) {
	if testing.Short() {
		t.Skip("load test with real processes")
	}
	var held, unrelated [][]byte
	for i := 0; i < loadHeld; i++ {
		held = append(held, encodePre(t, workerIdentity("reviewer"),
			fmt.Sprintf("held-%d", i), "reviewer#1", "review"))
	}
	for i := 0; i < loadUnrelated; i++ {
		unrelated = append(unrelated, encodePre(t, workerIdentity("other"),
			fmt.Sprintf("other-%d", i), "other#1", "do work"))
	}
	awaited := encodePreWriting(t, "awaited", "billing.md")
	runs := make([]*loadRun, loadRuns)
	for i := range runs {
		runs[i] = newLoadRun(t)
	}
	overloadCPU(t)

	var wg sync.WaitGroup
	for _, r := range runs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.drive(t, held, unrelated, awaited)
		}()
	}
	wg.Wait()

	for _, r := range runs {
		r.assertNothingLost(t)
	}
}
