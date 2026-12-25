package cli_test

// What the command line shows while launches are blocked: that the suite is
// blocked, the harness's message, when the next try is due and how many tries
// are left.

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
)

const blockMessage = "provider overloaded, please retry later"

var (
	blockWord = regexp.MustCompile(`(?i)block`)
	// blockOver matches a line saying that a block has ended.
	blockOver = regexp.MustCompile(`(?i)unblocked|no longer blocked|block\w*\b.*\b(ended|over|lifted|cleared)\b|\bend of (the )?block|launch\w*\b.*\b(work|succeed)\w*\b.*\bagain\b|\bresuming\b`)
	// inputHint matches a line naming both inputs, t and s.
	inputHint = regexp.MustCompile(`(?m)^.*(\bt\b.*\bs\b|\bs\b.*\bt\b).*$`)
)

// triesLeft matches a line giving n as the number of tries left.
func triesLeft(n string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b` + n + `\b[^\n]*\btr(y|ies)\b|\btr(y|ies)\b[^\n]*\b` + n + `\b`)
}

// localTime is hh:mm of a fixed day in the local zone, so its rendering does not
// depend on the zone the frontend formats in.
func localTime(hour, minute int) time.Time {
	return time.Date(2026, 8, 7, hour, minute, 0, 0, time.Local)
}

func blockStatusEvent(next time.Time, left int) domain.ProgressEvent {
	return domain.ProgressEvent{
		Kind:  domain.ProgressBlockStatus,
		Block: &domain.BlockStatus{Message: blockMessage, NextTry: next, TriesLeft: left},
	}
}

// shownFor runs `run` over a suite that emits events and returns everything
// printed.
func shownFor(t *testing.T, interactive bool, events ...domain.ProgressEvent) string {
	t.Helper()
	sessions := completeSessions()
	sessions.events = events
	stdout, stderr := &syncBuffer{}, &syncBuffer{}
	o := baseOptions(nil, nil, nil, &fakeSuiteRunner{})
	o.Stdout, o.Stderr = stdout, stderr
	o.Sessions = sessions
	o.Input = strings.NewReader("")
	o.Interactive = interactive
	cli.Execute(context.Background(), []string{"run", "main.suite.yaml", "--no-report"}, o)
	return stdout.String() + stderr.String()
}

func TestBlockDisplay_ShowsBlockedMessageNextTryAndTriesLeft(t *testing.T) {
	out := shownFor(t, false, blockStatusEvent(localTime(9, 47), 11))

	if !blockWord.MatchString(out) {
		t.Errorf("output does not say that the suite is blocked:\n%s", out)
	}
	if !strings.Contains(out, blockMessage) {
		t.Errorf("output does not show the harness's message:\n%s", out)
	}
	if !strings.Contains(out, "09:47") {
		t.Errorf("output does not show the time of the next try (09:47):\n%s", out)
	}
	if !triesLeft("11").MatchString(out) {
		t.Errorf("output does not show the 11 tries left:\n%s", out)
	}
}

func TestBlockDisplay_ShowsEveryNewTry(t *testing.T) {
	out := shownFor(t, false,
		blockStatusEvent(localTime(9, 47), 11),
		blockStatusEvent(localTime(10, 2), 10))

	for _, want := range []string{"09:47", "10:02"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks the try at %s:\n%s", want, out)
		}
	}
	if !triesLeft("10").MatchString(out) {
		t.Errorf("output does not show the 10 tries left of the second try:\n%s", out)
	}
}

func TestBlockDisplay_RepeatedStatusWithoutAChangePrintsNothingMore(t *testing.T) {
	status := blockStatusEvent(localTime(9, 47), 11)
	// Every kind carries the block, an invocation says nothing about it.
	dropped := domain.ProgressEvent{Kind: domain.ProgressRunDropped, TestID: "a", Repetition: 1, Repetitions: 1, Block: status.Block}
	invocation := domain.ProgressEvent{Kind: domain.ProgressInvocation}

	out := shownFor(t, false, status, status, invocation, dropped, status)

	if got := strings.Count(out, "09:47"); got != 1 {
		t.Errorf("the next try was shown %d times, want once:\n%s", got, out)
	}
	if blockOver.MatchString(out) {
		t.Errorf("output says the block ended although it did not:\n%s", out)
	}
}

func TestBlockDisplay_SaysWhenTheBlockEnds(t *testing.T) {
	endings := map[string]domain.ProgressEvent{
		"next event without a block":   {Kind: domain.ProgressTestStarted, TestID: "a", Repetition: 1, Repetitions: 1},
		"block status without a block": {Kind: domain.ProgressBlockStatus},
	}
	for name, ending := range endings {
		t.Run(name, func(t *testing.T) {
			out := shownFor(t, false, blockStatusEvent(localTime(9, 47), 11), ending)

			at := strings.Index(out, "09:47")
			if at < 0 || !blockOver.MatchString(out[at:]) {
				t.Errorf("output does not say after the block that it ended:\n%s", out)
			}
		})
	}
}

func TestBlockDisplay_NamesThePossibleInputsOnlyWhenAUserIsPresent(t *testing.T) {
	event := blockStatusEvent(localTime(9, 47), 11)

	if out := shownFor(t, true, event); !inputHint.MatchString(out) {
		t.Errorf("output does not name the inputs t and s when the block starts:\n%s", out)
	}
	if out := shownFor(t, false, event); inputHint.MatchString(out) {
		t.Errorf("output offers inputs although no user is present:\n%s", out)
	}
}
