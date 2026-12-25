package cli

// The commands over saved suites: recognition, flags, `list`, `report` and
// `delete`. `continue` is in saved_continue.go.

import (
	"context"
	"fmt"

	"mosaic-agent-test/internal/savedsuite"
)

// savedCommandFlagNames are the flags of each saved-suite command beyond the
// pre-scanned ones.
var savedCommandFlagNames = map[string]struct{ values, bools []string }{
	"list":     {},
	"continue": {values: []string{"subject-model", "format", "report-path"}, bools: []string{"yes", "no-report"}},
	"report":   {values: []string{"format", "report-path"}, bools: []string{"no-report"}},
	"delete":   {bools: []string{"yes"}},
}

// savedCommandFlagSet is commandFlagSet for the saved-suite commands. It
// returns (nil, nil) for any other command.
func savedCommandFlagSet(command string) (vf map[string]bool, bf map[string]bool) {
	names, ok := savedCommandFlagNames[command]
	if !ok {
		return nil, nil
	}
	vf, bf = map[string]bool{}, map[string]bool{}
	for name := range preScanValueFlags {
		vf[name] = true
	}
	for _, name := range names.values {
		vf[name] = true
	}
	for _, name := range names.bools {
		bf[name] = true
	}
	return vf, bf
}

// savedCommand checks the arguments of a saved-suite command and runs it.
func savedCommand(ctx context.Context, inv parsedInvocation, o Options) int {
	wantArgs := 1
	if inv.command == "list" {
		wantArgs = 0
	}
	if len(inv.positionals) < wantArgs {
		fmt.Fprintf(o.Stderr, "error: %s needs the ID of a saved suite; `list` shows the IDs\n", inv.command)
		return ExitUsage
	}
	if len(inv.positionals) > wantArgs {
		fmt.Fprintf(o.Stderr, "error: unexpected argument %q for %s\n", inv.positionals[wantArgs], inv.command)
		return ExitUsage
	}
	if o.Sessions == nil {
		fmt.Fprintf(o.Stderr, "error: the %q command is not available\n", inv.command)
		return ExitFailure
	}

	switch inv.command {
	case "continue":
		return continueCommand(ctx, inv, o)
	case "report":
		return reportCommand(inv, o)
	case "delete":
		return deleteCommand(inv, o)
	default:
		return listCommand(o)
	}
}

// listCommand writes one line per saved suite.
func listCommand(o Options) int {
	summaries, err := o.Sessions.List()
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: could not list the saved suites: %v\n", err)
		return ExitFailure
	}
	if len(summaries) == 0 {
		fmt.Fprintln(o.Stdout, "there are no saved suites")
		return ExitSuccess
	}
	for _, s := range summaries {
		fmt.Fprintln(o.Stdout, describeSaved(s))
	}
	return ExitSuccess
}

// describeSaved is the one-line description of a saved suite.
func describeSaved(s savedsuite.Summary) string {
	return fmt.Sprintf("%s  suite: %s  harness: %s  model: %s  started: %s  progress: %d/%d  %s",
		s.ID, s.SuiteID, s.HarnessID, s.Model, s.StartedAt.Local().Format("2006-01-02 15:04"),
		s.Done, s.Planned, savedState(s))
}

// savedState names the state of a saved suite.
func savedState(s savedsuite.Summary) string {
	switch {
	case s.Problem != "":
		return "damaged: " + s.Problem
	case s.InUse:
		return "in use"
	case s.Done >= s.Planned:
		return "finished"
	default:
		return "unfinished"
	}
}

// findSaved returns the listed summary of the saved suite id.
func findSaved(o Options, id string) (savedsuite.Summary, error) {
	summaries, err := o.Sessions.List()
	if err != nil {
		return savedsuite.Summary{}, err
	}
	for _, s := range summaries {
		if s.ID == id {
			return s, nil
		}
	}
	return savedsuite.Summary{}, savedsuite.ErrNotFound
}

// reportCommand creates the report of a saved suite, partial when unfinished.
func reportCommand(inv parsedInvocation, o Options) int {
	id := inv.positionals[0]
	format, err := resolveSavedReportFlags(inv)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: %v\n", err)
		return ExitUsage
	}

	result, err := o.Sessions.Report(id)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: cannot report %s: %v\n", id, err)
		return ExitFailure
	}
	summary, err := findSaved(o, id)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: cannot report %s: %v\n", id, err)
		return ExitFailure
	}
	inv.suitePath = summary.SuitePath
	path, err := resolveReportPath(inv, o)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: %v\n", err)
		return ExitUsage
	}

	if err := renderResult(o.Stdout, format, result); err != nil {
		fmt.Fprintf(o.Stderr, "error: rendering the report: %v\n", err)
		return ExitFailure
	}
	if path == "" {
		return ExitSuccess
	}
	if !writeReportFile(o, path, result) {
		return ExitFailure
	}
	notice := o.Stdout
	if format == "json" {
		notice = o.Stderr
	}
	fmt.Fprintf(notice, "report written to %s\n", path)
	return ExitSuccess
}

// resolveSavedReportFlags validates the report flags before anything is
// opened and returns the format.
func resolveSavedReportFlags(inv parsedInvocation) (string, error) {
	if v, ok := inv.flags["report-path"]; ok && v == "" && !inv.boolFlags["no-report"] {
		return "", usageError{"--report-path requires a non-empty value"}
	}
	return resolveFormat(inv)
}

// deleteCommand deletes one saved suite after the user agreed.
func deleteCommand(inv parsedInvocation, o Options) int {
	id := inv.positionals[0]
	summary, err := findSaved(o, id)
	if err != nil {
		fmt.Fprintf(o.Stderr, "error: cannot delete %s: %v\n", id, err)
		return ExitFailure
	}

	fmt.Fprintf(o.Stderr, "to be deleted: %s\n", describeSaved(summary))
	if !confirm(inv, o, "Delete this saved suite?") {
		fmt.Fprintln(o.Stderr, "nothing was deleted")
		return ExitFailure
	}
	if err := o.Sessions.Delete(id); err != nil {
		fmt.Fprintf(o.Stderr, "error: cannot delete %s: %v\n", id, err)
		return ExitFailure
	}
	fmt.Fprintf(o.Stdout, "deleted %s\n", id)
	return ExitSuccess
}
