package cli_test

// `list` shows one line per saved suite.

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/savedsuite"
)

var (
	unfinishedWord = regexp.MustCompile(`(?i)\bunfinished\b`)
	finishedWord   = regexp.MustCompile(`(?i)\bfinished\b`)
	inUseWords     = regexp.MustCompile(`(?i)\bin use\b`)
	damagedWord    = regexp.MustCompile(`(?i)\bdamaged\b`)
	timeOfDay      = regexp.MustCompile(`\b\d{1,2}:\d{2}\b`)
	eightOfEight   = regexp.MustCompile(`\b8\s*(/|of)\s*8\b`)
)

// listedLine returns the one output line naming id.
func listedLine(t *testing.T, output, id string) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, id) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("output =\n%s\nwant exactly one line naming %q, got %d", output, id, len(found))
	}
	return found[0]
}

func TestList_NoSavedSuitesSaysSo(t *testing.T) {
	sessions := newStoredSessions()
	sessions.summaries = nil

	r := runCommandLine(t, sessions, noUser(t), "list")

	if r.code != cli.ExitSuccess {
		t.Errorf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
	}
	if !regexp.MustCompile(`(?i)\bno\b.*saved`).MatchString(r.stdout.String()) {
		t.Errorf("stdout = %q, want a text saying there are no saved suites", r.stdout.String())
	}
}

func TestList_UnfinishedSuiteShowsAllFiveItems(t *testing.T) {
	sessions := newStoredSessions()
	sessions.summaries[0].SuiteID = "alpha-suite"
	sessions.summaries[0].SuitePath = "/suites/alpha-suite.suite.yaml"

	r := runCommandLine(t, sessions, noUser(t), "list")

	if r.code != cli.ExitSuccess {
		t.Fatalf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
	}
	line := listedLine(t, r.stdout.String(), fakeSavedID)
	for _, want := range []string{"alpha-suite", "claude-code", "model-x", "2026-03-04"} {
		if !strings.Contains(line, want) {
			t.Errorf("line = %q, want %q in it", line, want)
		}
	}
	if !timeOfDay.MatchString(line) {
		t.Errorf("line = %q, want the time of day of the start", line)
	}
	if !progressThreeOfEight.MatchString(line) {
		t.Errorf("line = %q, want the progress 3 of 8", line)
	}
	if !unfinishedWord.MatchString(line) {
		t.Errorf("line = %q, want it marked unfinished", line)
	}
}

func TestList_EverySuiteIsListedWithItsState(t *testing.T) {
	finished := unfinishedSummary("saved-b")
	finished.Done = finished.Planned
	busy := unfinishedSummary("saved-c")
	busy.InUse = true
	damaged := unfinishedSummary("saved-d")
	damaged.Done, damaged.Planned = 0, 0
	damaged.Problem = "manifest-is-cut-short"
	sessions := newStoredSessions()
	sessions.summaries = []savedsuite.Summary{unfinishedSummary("saved-a"), finished, busy, damaged}

	r := runCommandLine(t, sessions, noUser(t), "list")

	if r.code != cli.ExitSuccess {
		t.Fatalf("exit = %d (%s), want %d", r.code, r.stderr.String(), cli.ExitSuccess)
	}
	out := r.stdout.String()
	if line := listedLine(t, out, "saved-a"); !unfinishedWord.MatchString(line) || finishedWord.MatchString(line) {
		t.Errorf("line = %q, want it marked unfinished only", line)
	}
	if line := listedLine(t, out, "saved-b"); !finishedWord.MatchString(line) || unfinishedWord.MatchString(line) {
		t.Errorf("line = %q, want it marked finished only", line)
	}
	if line := listedLine(t, out, "saved-b"); !eightOfEight.MatchString(line) {
		t.Errorf("line = %q, want the progress 8 of 8", line)
	}
	if line := listedLine(t, out, "saved-c"); !inUseWords.MatchString(line) {
		t.Errorf("line = %q, want it marked in use", line)
	}
	line := listedLine(t, out, "saved-d")
	if !damagedWord.MatchString(line) || !strings.Contains(line, "manifest-is-cut-short") {
		t.Errorf("line = %q, want it marked damaged with the problem", line)
	}
	if finishedWord.MatchString(line) {
		t.Errorf("line = %q, a damaged suite is not finished", line)
	}
}

func TestList_FailureToReadTheSavedSuitesIsReported(t *testing.T) {
	sessions := newStoredSessions()
	sessions.listErr = errors.New("folder-unreadable")

	r := runCommandLine(t, sessions, noUser(t), "list")

	if r.code != cli.ExitFailure {
		t.Errorf("exit = %d, want %d", r.code, cli.ExitFailure)
	}
	if !strings.Contains(r.stderr.String(), "folder-unreadable") {
		t.Errorf("stderr = %q, want the cause", r.stderr.String())
	}
}
