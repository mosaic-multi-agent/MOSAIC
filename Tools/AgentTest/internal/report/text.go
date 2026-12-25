package report

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"mosaic-agent-test/internal/domain"
)

// renderText writes the human-readable terminal report: a header, one line
// per test naming its verdict and the outcome classes it exhibits (so an
// infrastructure fault never reads like a subject regression), one line per
// failed assertion, and a summary.
func renderText(w io.Writer, r Result) error {
	if err := writeHeader(w, r); err != nil {
		return err
	}
	if len(r.Tests) > 0 {
		for _, t := range r.Tests {
			if err := writeTestLine(w, t, r.Partial); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return writeSummary(w, r)
}

func writeHeader(w io.Writer, r Result) error {
	if r.Partial {
		if _, err := fmt.Fprintln(w, partialMark(r)); err != nil {
			return err
		}
	}
	for _, s := range r.FailureStatements() {
		if _, err := fmt.Fprintln(w, s.Headline); err != nil {
			return err
		}
	}
	if r.EffectiveRepetitions != nil {
		if _, err := fmt.Fprintf(w, "Repetitions: %d\n", *r.EffectiveRepetitions); err != nil {
			return err
		}
	} else {
		if _, err := fmt.Fprintf(w, "Repetitions: suite default\n"); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(w, "Suite: %s\n", r.SuiteID); err != nil {
		return err
	}
	if r.ModelVerdict == domain.ModelVerdictVerified && r.ModelLabel != "" {
		if _, err := fmt.Fprintf(w, "Model: %s\n", r.ModelLabel); err != nil {
			return err
		}
	}
	if r.CatalogFolder != "" {
		if _, err := fmt.Fprintf(w, "Catalog: %s\n", r.CatalogFolder); err != nil {
			return err
		}
	}
	if r.ToolVersion != "" {
		if _, err := fmt.Fprintf(w, "Tool version: %s\n", r.ToolVersion); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w, harnessVersionsLine(r.HarnessVersions)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Started: %s\n", r.StartedAt.Format(time.RFC3339)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Finished: %s\n", r.FinishedAt.Format(time.RFC3339)); err != nil {
		return err
	}
	_, err := fmt.Fprintln(w)
	return err
}

func writeTestLine(w io.Writer, t TestReport, partial bool) error {
	achievedPct := "n/a"
	if t.Aggregate.Counted > 0 {
		achievedPct = fmt.Sprintf("%.0f%%", t.Aggregate.PassRate*100)
	}
	requiredPct := fmt.Sprintf("%.0f%%", t.Aggregate.RequiredPassRate*100)
	stats := fmt.Sprintf("%d/%d passed (%s, required %s)",
		t.Aggregate.Passed, t.Aggregate.Counted, achievedPct, requiredPct)
	stats += repetitionProgress(t, partial)
	line := fmt.Sprintf("%s: %s %s", t.TestName, t.Aggregate.Verdict, stats)
	if classes := testClasses(t); len(classes) > 0 {
		names := make([]string, len(classes))
		for i, c := range classes {
			names[i] = string(c)
		}
		line += fmt.Sprintf(" [%s]", strings.Join(names, ","))
	}
	if t.Aggregate.InfrastructureFailure {
		line += " (infrastructure failure)"
	}
	if _, err := fmt.Fprintln(w, line); err != nil {
		return err
	}
	// seenConditions tracks (Kind, Detail) pairs already rendered for this
	// test. Conditions identical across multiple runs appear only once.
	seenConditions := make(map[string]bool)

	for _, recorded := range t.Runs {
		run := recorded.Shown()
		for _, a := range run.Assertions {
			switch a.Outcome {
			case domain.AssertionPass:
				target := ""
				if a.Target != "" {
					target = "[" + a.Target + "]"
				}
				detail := ""
				if a.Detail != "" {
					detail = fmt.Sprintf(" (%s)", a.Detail)
				}
				if _, err := fmt.Fprintf(w, "  + %s%s: expected %q, got %q%s\n", a.Class, target, a.Expected, a.Actual, detail); err != nil {
					return err
				}
			case domain.AssertionFail:
				detail := ""
				if a.Detail != "" {
					detail = fmt.Sprintf(" (%s)", a.Detail)
				}
				if _, err := fmt.Fprintf(w, "  - %s: expected %q, got %q%s\n", a.Class, a.Expected, a.Actual, detail); err != nil {
					return err
				}
			case domain.AssertionNotEvaluated:
				if _, err := fmt.Fprintf(w, "  ~ %s: not_evaluated (%s)\n", a.Class, a.Detail); err != nil {
					return err
				}
			}
		}
		for _, c := range run.Conditions {
			key := string(c.Kind) + "\x00" + c.Detail
			if seenConditions[key] {
				continue
			}
			seenConditions[key] = true
			if _, err := fmt.Fprintf(w, "  ! %s: %s\n", c.Kind, c.Detail); err != nil {
				return err
			}
		}
		for _, reason := range run.Reasons {
			if _, err := fmt.Fprintf(w, "  ? %s\n", reason); err != nil {
				return err
			}
		}
		if run.RetainedSandboxPath != "" {
			if _, err := fmt.Fprintf(w, "  retained sandbox: %s\n", run.RetainedSandboxPath); err != nil {
				return err
			}
		}
		if run.Subject.ExitCode != 0 {
			stderr := run.Subject.Stderr
			const maxStderrDisplay = 500
			if len(stderr) > maxStderrDisplay {
				stderr = stderr[:maxStderrDisplay] + "..."
			}
			if _, err := fmt.Fprintf(w, "  subject exited %d: %s\n", run.Subject.ExitCode, stderr); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "  subject version: %s\n", subjectVersionOrUnknown(run.SubjectVersion)); err != nil {
			return err
		}
		if err := writeRunModels(w, run); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "  harness: %s\n", subjectVersionOrUnknown(run.HarnessID)); err != nil {
			return err
		}
		if run.HarnessVersion != "" {
			if _, err := fmt.Fprintf(w, "  harness version: %s\n", run.HarnessVersion); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "  termination reason: %s\n", subjectVersionOrUnknown(run.TerminationReason)); err != nil {
			return err
		}
	}
	return writeExclusions(w, t)
}

// writeExclusions renders excluded-run details so a reader can see why each
// run did not count without inspecting a retained sandbox.
func writeExclusions(w io.Writer, t TestReport) error {
	for _, excl := range t.Aggregate.Exclusions {
		reason, detail := shownExclusion(t, excl)
		terminationReason := excl.TerminationReason
		if terminationReason == "" {
			terminationReason = "unknown"
		}
		if _, err := fmt.Fprintf(w, "  excluded [%s]: %s (%s)\n", reason, detail, terminationReason); err != nil {
			return err
		}
	}
	return nil
}

// shownExclusion is the exclusion's printed reason and detail. A run that did
// not start or hit a tool error has no model evidence because of that failure,
// so missing evidence is not named as the reason.
func shownExclusion(t TestReport, excl domain.ExcludedRun) (domain.ExclusionReason, string) {
	if excl.Reason == domain.ExclusionModelEvidenceMissing {
		for _, run := range t.Runs {
			if run.Key != excl.Key {
				continue
			}
			if kind := run.FailureKind(); kind == FailureNotStarted || kind == FailureToolError {
				return domain.ExclusionInfrastructure, run.FailureCause()
			}
		}
	}
	return excl.Reason, excl.Detail
}

func writeSummary(w io.Writer, r Result) error {
	if err := writeStatements(w, r.FailureStatements()); err != nil {
		return err
	}
	totals := formatTotals(r.Counts)
	var err error
	if totals == "" {
		_, err = fmt.Fprintln(w, "Totals:")
	} else {
		_, err = fmt.Fprintf(w, "Totals: %s\n", totals)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "Infrastructure failures: %d\n", r.InfrastructureFailures)
	return err
}

// writeStatements prints each headline followed by one line per cause.
func writeStatements(w io.Writer, statements []FailureStatement) error {
	for _, s := range statements {
		if _, err := fmt.Fprintln(w, s.Headline); err != nil {
			return err
		}
		for _, cause := range s.Causes {
			if _, err := fmt.Fprintf(w, "  - %s\n", cause); err != nil {
				return err
			}
		}
	}
	return nil
}

// formatTotals renders r's verdict counts as "KEY=n" entries, sorted
// alphabetically so the line is diff-stable across runs.
func formatTotals(counts map[domain.Verdict]int) string {
	keys := make([]string, 0, len(counts))
	for v := range counts {
		keys = append(keys, string(v))
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%d", k, counts[domain.Verdict(k)]))
	}
	return strings.Join(parts, " ")
}

// writeRunModels prints the run's observed subject model line, for a
// verified run only. A run that is not verified carries no model label; its
// selected and observed values appear only in the excluded-run detail.
func writeRunModels(w io.Writer, run RunReport) error {
	label := run.ModelLabel()
	if label == "" {
		return nil
	}
	_, err := fmt.Fprintf(w, "  observed subject model: %s\n", label)
	return err
}
