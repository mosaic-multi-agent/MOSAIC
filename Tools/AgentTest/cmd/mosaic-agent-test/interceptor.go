// The interceptor route: the short-lived process a harness's interception
// point reaches once per intercepted call.
//
// This file wires internal/interceptor.Run to a concrete harness adapter,
// the real file-backed run state, invocation log and side-effect applier.
// main.go dispatches here — before any terminal detection and before any
// frontend selection — when the invocation's first argument is
// InterceptorSubcommand.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fixtures"
	"mosaic-agent-test/internal/interceptor"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runstate"
	"mosaic-agent-test/internal/sideeffects"
)

// maxWaitHold bounds --wait-hold, so a held answer can never stall a harness.
const maxWaitHold = time.Second

// runIntercept parses the interceptor route's arguments, wires the real
// collaborators and drives interceptor.Run. It returns zero whenever the call
// was answered. A call that had to be refused but cannot be answered returns
// 2 with only the neutral refusal text on stderr, which a harness may show to
// the subject; the cause goes to the run's fault record.
func runIntercept(args []string, stdin, stdout, stderr *os.File) (exitCode int) {
	fs := flag.NewFlagSet(InterceptorSubcommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspace := fs.String("workspace", "", "the subject's working directory")
	controlDir := fs.String("control-dir", "", "the control directory, sibling of --workspace")
	harnessID := fs.String("harness", "", "the harness identity, e.g. claude-code")
	phase := fs.String("phase", "", "the interception phase, e.g. pre, post, release or dispatch_failed")
	waitHold := fs.Duration("wait-hold", 0, "how long a wait answer is held before it is written, 0 to 1s")

	unanswerable := func(cause error) int {
		return refuseUnanswered(*controlDir, domain.InterceptionPhase(*phase), stderr, cause)
	}
	defer func() {
		if r := recover(); r != nil {
			exitCode = unanswerable(fmt.Errorf("unexpected panic: %v", r))
		}
	}()

	if err := fs.Parse(args); err != nil {
		return unanswerable(fmt.Errorf("parsing interceptor arguments: %w", err))
	}
	if *waitHold < 0 || *waitHold > maxWaitHold {
		return unanswerable(fmt.Errorf("--wait-hold must be from 0 to %s", maxWaitHold))
	}
	if *controlDir == "" {
		return unanswerable(errors.New("--control-dir is required"))
	}

	adapter, err := newAdapter(*harnessID, adapterOptions{})
	if err != nil {
		// No adapter means no way to answer in the harness's own terms.
		return unanswerable(err)
	}

	clock := systemClock{}
	store := runstate.NewStore(*controlDir, clock)
	log := invlog.NewLog(domain.Sandbox{ControlDir: *controlDir}.InvocationLogPath())

	resolver, resolverErr := fixtures.NewResolver(*controlDir)
	if resolverErr != nil {
		resolverErr = fmt.Errorf("resolving fixture root: %w", resolverErr)
	}
	registry, registryErr := interceptor.LoadRegistry(*controlDir)
	groups, groupsErr := interceptor.LoadGroups(*controlDir)

	// TestID, RunNumber, and RunID are read from the run state document itself
	// (setup writes them at Initialize), not from command-line arguments: the
	// same sandbox is addressed by every interceptor process for the run's
	// lifetime. An unreadable state is a setup fault, reported before the
	// plugin guard, which cannot judge the plugin without the run ID. An
	// absent one is left to the shell, which finds it when it updates it.
	var testID string
	var runNumber int
	var runID string
	var stateErr error
	if current, readErr := store.Read(); readErr == nil {
		testID = current.TestID
		runNumber = current.RunNumber
		runID = current.RunID
	} else if !errors.Is(readErr, runstate.ErrStateAbsent) {
		stateErr = fmt.Errorf("reading the run state: %w", readErr)
	}

	cfg := interceptor.Config{
		ControlDir: *controlDir,
		SubjectDir: *workspace,
		Phase:      domain.InterceptionPhase(*phase),

		Adapter: adapter,
		State:   store,
		Log:     log,
		Effects: sideeffects.NewApplier(resolver),
		Clock:   clock,

		Registry: registry,
		Groups:   groups,

		TestID:    testID,
		RunNumber: runNumber,
		RunID:     runID,
		SetupErr:  errors.Join(checkSubjectDir(*workspace), resolverErr, registryErr, groupsErr, stateErr),
		WaitHold:  *waitHold,

		In:   stdin,
		Out:  stdout,
		Diag: stderr,
	}

	return interceptor.Run(context.Background(), cfg)
}

// checkSubjectDir reports a subject folder that is not known: missing, empty
// or relative. A relative one could only be resolved against the current
// directory, which is wherever the harness happens to be.
func checkSubjectDir(dir string) error {
	if filepath.IsAbs(dir) {
		return nil
	}
	return fmt.Errorf("unknown subject folder: --workspace must be an absolute path, got %q", dir)
}

// refuseUnanswered handles a failure that leaves no way to answer the call. A
// call that only observes is left unanswered and exits zero; a dispatch-failed
// call does so too, after its fault is recorded.
func refuseUnanswered(controlDir string, phase domain.InterceptionPhase, stderr io.Writer, cause error) int {
	if controlDir != "" && interceptor.RecordsFault(phase) {
		// Best effort: the refusal below does not depend on the record.
		_ = interceptor.RecordFault(controlDir, systemClock{}.Now(), domain.InfrastructureFault{Cause: cause.Error()})
	}
	if interceptor.ObservationOnly(phase) {
		return 0
	}
	fmt.Fprintln(stderr, interceptor.RefusalText)
	return 2
}

// systemClock is the real wall clock. Every other Clock in this module
// exists to make a protocol testable without sleeping; this process is the
// real thing, so it uses the real clock.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }
