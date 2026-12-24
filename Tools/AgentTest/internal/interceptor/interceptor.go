// Package interceptor is the imperative shell around the pure decision core
// (internal/intercept): the short-lived process a harness's interception
// point reaches once per intercepted call.
//
// All decision-making stays in internal/intercept — this package sequences
// I/O and nothing else, so any conditional here that looks like policy
// belongs upstream. Whatever goes wrong — absent state, corrupt state, a lock
// it cannot acquire, a payload it cannot parse, a side effect it cannot write,
// or a panic anywhere inside — it still answers, and it fails closed: a call
// that could let a real collaborator run is refused, and the cause is recorded
// so the run is reported as a failure of the tool, not of the subject.
package interceptor

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/intercept"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
	"mosaic-agent-test/internal/sideeffects"
)

// FlushDelay is a deliberate pause before Run returns, so the reply written
// to Config.Out is fully flushed before the process embedding this shell
// exits. The first-generation implementation lost completion records
// intermittently without it (see Research.md); the value is carried forward
// from that implementation rather than rediscovered.
const FlushDelay = 75 * time.Millisecond

// Config is everything the shell needs. All of it arrives explicitly;
// nothing is inferred from the process working directory, because the
// harness may launch this process from anywhere.
type Config struct {
	ControlDir string
	SubjectDir string
	Phase      domain.InterceptionPhase

	Adapter domain.HarnessAdapter
	State   runstate.Store
	Log     invlog.Log
	Effects sideeffects.Applier
	Clock   domain.Clock

	// Registry and Groups are read from the control directory by the caller
	// and passed in, so the shell's sequencing is testable without a
	// filesystem behind them.
	Registry domain.StubRegistry
	Groups   []domain.ParallelGroup

	TestID    string
	RunNumber int

	// RunID is the run's identifier, read back from the persisted run state
	// by the caller. Empty when the read did not succeed — a legal state that
	// leaves placeholder expansion yielding an empty segment rather than
	// failing the interception.
	RunID string

	// SetupErr, when non-nil, is a fault found before the shell started, for
	// example an unreadable registry. Every pre and release call is then
	// refused with it as the cause.
	SetupErr error

	// WaitHold is how long a process keeps a "wait" answer back before writing
	// it. Zero answers at once.
	WaitHold time.Duration

	In   io.Reader
	Out  io.Writer
	Diag io.Writer
}

// Run performs one interception and answers it.
//
// Ordering: the native payload is read and translated outside any lock; the
// early-exit sentinel is checked next, also without a lock — a halted call
// needs no state; state is then read, decided (via intercept.Decide) and
// committed atomically as a single lock-guarded read-modify-write, with
// nothing else done under that lock; side effects and log records are applied
// and appended after the lock is released but before the reply is written, so
// a subject acting immediately on the reply cannot outrun either; the reply is
// written and flushed last.
//
// Every failure, a panic included, converges on interception.fail. It returns
// zero whenever a well-formed answer was written, and exitUnanswered when a
// call that had to be refused could not be answered at all.
//
// Lock reclamation: runstate.Store.Update reports reclamation to its caller
// and does not log it, because runstate may not import invlog. Run is that
// caller: on UpdateResult.LockReclaimed it appends a RecordRun record with
// RunEventLockReclaimed, naming the prior holder.
//
// Early exit: when intercept.Decide sets Decision.TerminateSubject, Run writes
// the sentinel file the driver's supervisor watches. Later dispatches in the
// same sandbox halt on entry.
func Run(ctx context.Context, cfg Config) int {
	// FlushDelay runs after everything else, including the deferred panic
	// recovery below, so the reply is fully flushed before this process (or
	// this call, inside a test) returns.
	defer time.Sleep(FlushDelay)
	return runOneInterception(ctx, cfg)
}

// runOneInterception drives the sequence described on Run, containing every
// failure — including a panic anywhere in this function or anything it calls —
// behind a single outermost boundary.
func runOneInterception(ctx context.Context, cfg Config) (exitCode int) {
	s := &interception{cfg: cfg}

	defer func() {
		if r := recover(); r != nil {
			exitCode = s.fail(fmt.Errorf("unexpected panic: %v", r))
		}
	}()

	native, err := io.ReadAll(cfg.In)
	if err != nil {
		return s.fail(fmt.Errorf("reading native payload: %w", err))
	}

	call, err := cfg.Adapter.TranslateCall(cfg.Phase, native)
	if err != nil {
		return s.fail(fmt.Errorf("translating native payload: %w", err))
	}
	s.call, s.haveCall = call, true

	if cfg.SetupErr != nil {
		if !ObservationOnly(cfg.Phase) {
			return s.fail(cfg.SetupErr)
		}
		// A dispatch-failed call is still processed, so the dispatch is
		// settled, but the fault must not go unrecorded.
		if RecordsFault(cfg.Phase) {
			s.recordFailure(cfg.SetupErr)
		}
	}

	// Halt-on-entry: a file-existence test only, so a halted call needs no
	// state and this shell never reaches runstate for it.
	if haltsAfterStop(call) && sentinelPresent(cfg.ControlDir) {
		return s.haltOnEntry()
	}

	if call.Phase == domain.PhasePre {
		if cause := pluginFault(ctx, cfg); cause != "" {
			return s.refuseForPlugin(cause)
		}
	}

	// The state read, the decision and the commit happen inside one
	// lock-guarded read-modify-write. Nothing else — no side effects, no log
	// append — happens inside the lock: it sits on the critical path of a
	// live agent turn.
	var decision intercept.Decision
	updateResult, err := cfg.State.Update(func(current domain.RunState) (domain.RunState, error) {
		d, decideErr := intercept.Decide(intercept.Input{
			Call:     call,
			State:    current,
			Registry: cfg.Registry,
			Groups:   cfg.Groups,
			Now:      cfg.Clock.Now(),
			RunID:    cfg.RunID,
		})
		if decideErr != nil {
			return domain.RunState{}, decideErr
		}
		decision = d
		return current.Apply(d.Delta), nil
	})
	if err != nil {
		return s.fail(fmt.Errorf("updating run state: %w", err))
	}
	s.decision = &decision

	// Translated before anything is created or logged, so a reply that cannot
	// be produced leaves no record of a delivery.
	reply, err := cfg.Adapter.TranslateOutcome(decision.Outcome, call)
	if err != nil {
		return s.fail(fmt.Errorf("translating outcome: %w", err))
	}

	records := append([]domain.LogRecord{}, decision.Records...)

	// runstate.Store.Update reports reclamation but cannot log it itself
	// (runstate may not import invlog); surfacing it is this shell's
	// obligation, because swallowing it would turn a lost state update into
	// a silently wrong verdict.
	if updateResult.LockReclaimed {
		records = append(records, domain.LogRecord{
			Kind:      domain.RecordRun,
			TestID:    cfg.TestID,
			RunNumber: cfg.RunNumber,
			Timestamp: cfg.Clock.Now(),
			Event:     domain.RunEventLockReclaimed,
			Detail: fmt.Sprintf(
				"lock reclaimed from prior holder pid=%d host=%q acquired_at=%s",
				updateResult.PriorHolder.PID, updateResult.PriorHolder.Host,
				updateResult.PriorHolder.AcquiredAt.Format(time.RFC3339Nano)),
		})
	}

	// Side effects and log records are applied after the lock releases but
	// before the reply is emitted, so a subject acting immediately on the
	// reply cannot outrun either.
	if len(decision.SideEffects) > 0 {
		// Expand the run-ID placeholder in every effect's path before Apply
		// is called. This mirrors seedFile's expand-then-write shape and
		// ensures the escape guard inside Apply evaluates the post-expansion
		// path. Content expansion (both inline and $ref-resolved) happens
		// inside Apply after $ref resolution.
		expanded := make([]domain.FileEffect, len(decision.SideEffects))
		for i, e := range decision.SideEffects {
			e.Path = strings.ReplaceAll(e.Path, domain.RunIDPlaceholder, cfg.RunID)
			expanded[i] = e
		}
		values := domain.PlaceholderValues{RunID: cfg.RunID, AgentInstanceID: call.Message.AgentInstanceID}
		if _, err := cfg.Effects.Apply(cfg.SubjectDir, expanded, values); err != nil {
			return s.fail(fmt.Errorf("applying side effects: %w", err))
		}
	}

	if len(records) > 0 {
		if err := cfg.Log.Append(records...); err != nil {
			return s.fail(fmt.Errorf("appending log records: %w", err))
		}
	}
	s.logged = true

	holdWait(ctx, cfg.WaitHold, decision.Outcome.Kind)
	if _, err := cfg.Out.Write(reply); err != nil {
		return s.fail(fmt.Errorf("writing reply: %w", err))
	}

	// Early exit: the sentinel the driver's supervisor watches for. Written
	// after the reply so the supervisor cannot observe the sentinel and cancel
	// the subject's context before the Nth reply reaches the subject.
	if decision.TerminateSubject {
		if err := writeSentinel(cfg.ControlDir); err != nil {
			// The reply was already delivered, so nothing can be refused; the
			// run was not stopped as declared, which is recorded as a fault.
			cause := fmt.Errorf("writing early-exit sentinel: %w", err)
			s.diagnose(cause)
			s.recordFailure(cause)
		}
	}
	return 0
}

// haltOnEntry answers a call that arrived after the run was stopped, without
// reading or changing run state.
func (s *interception) haltOnEntry() int {
	outcome := domain.InterceptionOutcome{
		Kind:             domain.OutcomeHalt,
		HaltReason:       domain.HaltEarlyExit,
		CorrelationToken: s.call.CorrelationToken,
		Message:          "This operation cannot proceed further in this run.",
	}
	reply, err := s.cfg.Adapter.TranslateOutcome(outcome, s.call)
	if err != nil {
		return s.fail(fmt.Errorf("translating halt-on-entry outcome: %w", err))
	}
	if _, err := s.cfg.Out.Write(reply); err != nil {
		return s.fail(fmt.Errorf("writing halt-on-entry reply: %w", err))
	}
	return 0
}

// sentinelPresent reports whether the early-exit sentinel has been written
// into controlDir by a previous interception in this sandbox.
func sentinelPresent(controlDir string) bool {
	_, err := os.Stat(filepath.Join(controlDir, domain.EarlyExitSentinelName))
	return err == nil
}

// writeSentinel writes the early-exit sentinel the driver's supervisor
// watches for.
func writeSentinel(controlDir string) error {
	if err := os.MkdirAll(controlDir, 0o755); err != nil {
		return fmt.Errorf("interceptor: creating control dir %s: %w", controlDir, err)
	}
	path := filepath.Join(controlDir, domain.EarlyExitSentinelName)
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		return fmt.Errorf("interceptor: writing sentinel %s: %w", path, err)
	}
	return nil
}
