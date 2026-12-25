package cli

// `continue` runs what is missing of a saved suite, restarting changed tests
// only after the user agreed.

import (
	"context"
	"errors"
	"fmt"

	"mosaic-agent-test/internal/suitecheck"
	"mosaic-agent-test/internal/suitesession"
)

// continueCommand checks the saved suite, obtains the agreement for results
// that would be dropped, and runs it.
func continueCommand(ctx context.Context, inv parsedInvocation, o Options) int {
	id := inv.positionals[0]
	format, err := resolveSavedReportFlags(inv)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: %v\n", err)
		return ExitUsage
	}
	if v, ok := inv.flags["subject-model"]; ok && v == "" {
		fmt.Fprintln(o.Stderr, "error: --subject-model requires a non-empty value")
		return ExitUsage
	}
	selection := suitesession.Selection{HarnessID: inv.flags["harness"], SubjectModel: inv.flags["subject-model"]}

	check, err := o.Sessions.Check(ctx, id, selection)
	if err != nil {
		return reportContinueError(o, id, err)
	}
	if len(check.Refusals) > 0 {
		return reportContinueError(o, id, &suitesession.RefusedError{Refusals: check.Refusals})
	}

	var confirmed []string
	if len(check.Changed) > 0 {
		fmt.Fprintln(o.Stderr, "these tests changed and would start over:")
		showChangedTests(o, check.Changed)
		if !confirm(inv, o, "Drop these results and continue?") {
			fmt.Fprintln(o.Stderr, "nothing was dropped or run")
			return ExitFailure
		}
		for _, c := range check.Changed {
			confirmed = append(confirmed, c.ID)
		}
	}

	if interruptPending(o) {
		fmt.Fprintln(o.Stderr, "interrupted; nothing was dropped or run")
		return ExitFailure
	}

	queue, err := o.Sessions.Continue(ctx, id, selection, confirmed)
	if err != nil {
		return reportContinueError(o, id, err)
	}
	return runContinued(ctx, inv, o, queue, format)
}

// runContinued runs the opened suite and reports how it ended.
func runContinued(ctx context.Context, inv parsedInvocation, o Options, queue suitesession.Queue, format string) int {
	defer func() {
		if err := queue.Close(); err != nil {
			fmt.Fprintf(o.Stderr, "error: closing the saved suite: %v\n", err)
		}
	}()

	if interruptPending(o) {
		return reportInterruptedQueue(o, queue)
	}

	progressWriter := o.Stdout
	if format == "json" {
		progressWriter = o.Stderr
	}
	outcome, ok := runNext(ctx, o, queue, progressWriter)
	if !ok {
		fmt.Fprintln(o.Stderr, "error: the saved suite was not run")
		return ExitFailure
	}

	inv.suitePath = outcome.Suite.SuitePath
	path, err := resolveReportPath(inv, o)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: %v\n", err)
		return ExitUsage
	}
	return finishSavedSuite(o, savedRunRequest{format: format, reportPath: path}, outcome)
}

// showChangedTests lists each changed test with the results it would lose.
func showChangedTests(o Options, changed []suitecheck.ChangedTest) {
	for _, c := range changed {
		fmt.Fprintf(o.Stderr, "  %s: %d finished repetitions would be dropped\n", c.ID, c.Finished)
	}
}

// reportContinueError says why the saved suite was not continued.
func reportContinueError(o Options, id string, err error) int {
	var refused *suitesession.RefusedError
	var unconfirmed *suitesession.ConfirmationError
	switch {
	case errors.Is(err, suitesession.ErrNothingToRun):
		fmt.Fprintf(o.Stderr,
			"all repetitions are done and no test changed; create the report with: mosaic-agent-test report %s\n", id)
		return ExitSuccess
	case errors.As(err, &refused):
		fmt.Fprintf(o.Stderr, "cannot continue %s:\n", id)
		for _, r := range refused.Refusals {
			fmt.Fprintf(o.Stderr, "  %s\n", r.Detail)
		}
	case errors.As(err, &unconfirmed):
		fmt.Fprintln(o.Stderr, "tests changed after they were checked; nothing was dropped or run:")
		showChangedTests(o, unconfirmed.Changed)
	default:
		fmt.Fprintf(o.Stderr, "error: cannot continue %s: %v\n", id, err)
	}
	return ExitFailure
}
