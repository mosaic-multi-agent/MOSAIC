package cli

// `run` through the saved-suite service: the suite is saved before its first
// repetition, and only a finished suite gets a report.

import (
	"context"
	"fmt"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

// savedRunRequest is what `run` has resolved from the command line.
type savedRunRequest struct {
	in         preflight.Input
	format     string
	reportPath string // empty: no report file
	block      domain.BlockSettings
}

// runSavedSuite pre-flights, saves and runs one suite.
func runSavedSuite(ctx context.Context, inv parsedInvocation, o Options, req savedRunRequest) int {
	plan, rep, err := o.Sessions.Preflight(req.in)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: could not pre-flight the suite: %v\n", err)
		return ExitFailure
	}
	if rep.HasErrors() {
		renderPreflightReport(o.Stderr, rep)
		return ExitPreflight
	}

	maxConcurrentRuns, err := resolveMaxConcurrentRuns(inv)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: %v\n", err)
		return ExitUsage
	}

	if interruptPending(o) {
		fmt.Fprintln(o.Stderr, "interrupted; nothing was saved or run")
		return ExitFailure
	}

	queue, err := o.Sessions.Start(ctx, []suitesession.NewSuite{{
		Input:             req.in,
		Plan:              plan,
		WorkspaceRoot:     resolveWorkspaceRoot(inv, o),
		Retention:         resolveRetention(inv),
		MaxConcurrentRuns: maxConcurrentRuns,
		Block:             req.block,
	}})
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: could not save the suite: %v\n", err)
		return ExitFailure
	}
	defer func() {
		if err := queue.Close(); err != nil {
			fmt.Fprintf(o.Stderr, "error: closing the saved suite: %v\n", err)
		}
	}()

	if interruptPending(o) {
		return reportInterruptedQueue(o, queue)
	}

	progressWriter := o.Stdout
	if req.format == "json" {
		progressWriter = o.Stderr
	}
	outcome, ok := runNext(ctx, o, queue, progressWriter)
	if !ok {
		fmt.Fprintln(o.Stderr, "error: the saved suite was not run")
		return ExitFailure
	}
	outcome.Report.EffectiveRepetitions = req.in.Overrides.Repetitions
	return finishSavedSuite(o, req, outcome)
}

// finishSavedSuite reports how a suite ended and returns the exit code.
func finishSavedSuite(o Options, req savedRunRequest, outcome suitesession.Outcome) int {
	if outcome.End.Reason != suite.EndComplete {
		return reportUnfinished(o, outcome)
	}

	result := outcome.Report
	if err := renderResult(o.Stdout, req.format, result); err != nil {
		fmt.Fprintf(o.Stderr, "error: rendering the report: %v\n", err)
		return ExitFailure
	}
	if req.reportPath != "" {
		writeReportFile(o, req.reportPath, result)
	}
	return exitCodeForResult(result)
}

// reportUnfinished tells the user that the unfinished suite is saved.
func reportUnfinished(o Options, outcome suitesession.Outcome) int {
	end := outcome.End
	fmt.Fprintf(o.Stderr, "suite not finished (%s); no report written\n", end.Reason)
	if end.Message != "" {
		fmt.Fprintf(o.Stderr, "cause: %s\n", end.Message)
	}
	if end.Err != nil {
		fmt.Fprintf(o.Stderr, "cause: %v\n", end.Err)
	}
	saved := outcome.Suite
	fmt.Fprintf(o.Stderr, "the suite is saved as %s: %d of %d repetitions done\n",
		saved.SavedSuiteID, saved.Done, saved.Planned)

	switch end.Reason {
	case suite.EndStopped, suite.EndBlocked:
		if end.Reason == suite.EndBlocked {
			fmt.Fprintln(o.Stderr, "gave up: launches were still blocked after the last try")
		}
		fmt.Fprintf(o.Stderr, "continue it with: mosaic-agent-test continue %s\n", saved.SavedSuiteID)
		return ExitUnfinished
	default:
		return ExitFailure
	}
}
