package cli_test

// Typed actions during a run: trying at once, stopping and letting running runs
// finish, stopping at once, and riding out a block without a user.

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/suite"
)

var (
	// The tally line counts "Finished" runs, so only the whole word counts.
	offersToFinish = regexp.MustCompile(`(?i)\bfinish\b`)
	offersToStop   = regexp.MustCompile(`(?i)at once|immediately|\bnow\b`)
)

// assertStopOffered waits until both ways of stopping are offered in what was
// printed after m. Call it while the suite still runs.
func assertStopOffered(t *testing.T, s *session, m outputMark) {
	t.Helper()
	deadline := time.Now().Add(actionTimeout)
	for {
		out := s.since(m)
		if offersToFinish.MatchString(out) && offersToStop.MatchString(out) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stop question does not offer to let runs finish and to stop at once:\n%s", s.output())
		}
		time.Sleep(time.Millisecond)
	}
}

// assertStopped checks the end of a stopped session: nothing left running, the
// suite closed, and the user told how to continue.
func assertStopped(t *testing.T, s *session, code int) {
	t.Helper()
	if code != cli.ExitUnfinished {
		t.Errorf("exit code = %d, want %d:\n%s", code, cli.ExitUnfinished, s.output())
	}
	if got := s.sessions.ended().Reason; got != suite.EndStopped {
		t.Errorf("suite ended %q, want %q", got, suite.EndStopped)
	}
	if _, active := s.sessions.runner.counts(); active != 0 {
		t.Errorf("%d runs still active after the command returned", active)
	}
	if s.sessions.closes != 1 {
		t.Errorf("queue closed %d times, want 1", s.sessions.closes)
	}
	if !strings.Contains(s.output(), "continue "+fakeSavedID) {
		t.Errorf("the user is not told to continue with `continue %s`:\n%s", fakeSavedID, s.output())
	}
}

func assertCalls(t *testing.T, s *session, want int) {
	t.Helper()
	if calls, _ := s.sessions.runner.counts(); calls != want {
		t.Errorf("%d runs started, want %d", calls, want)
	}
}

func TestRunActions_TTriesAtOnceDuringABlock(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	s.enterBlock()

	s.typeLine("t")

	for range liveRuns {
		s.nextRun().pass()
	}
	if code := s.exitCode(); code != cli.ExitSuccess {
		t.Errorf("exit code = %d, want %d:\n%s", code, cli.ExitSuccess, s.output())
	}
}

func TestRunActions_StopAndLetFinish_FinishesTheRunningRunOnly(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	run := s.nextRun()

	m := s.mark()
	s.typeLine("s")
	assertStopOffered(t, s, m)
	s.typeLines("f")

	if run.ctx.Err() != nil {
		t.Fatal("the running run was cancelled, want it to finish")
	}
	run.pass()
	assertStopped(t, s, s.exitCode())
	assertCalls(t, s, 1)
}

func TestRunActions_StopAtOnce_CancelsTheRunningRun(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	s.nextRun()

	s.typeLine("s")
	s.typeLine("n")

	assertStopped(t, s, s.exitCode())
	assertCalls(t, s, 1)
}

func TestRunActions_RunsGoOnWhileTheQuestionIsOpen_AndOtherAnswersGoOn(t *testing.T) {
	for name, answer := range map[string]string{"another word": "x", "empty line": ""} {
		t.Run(name, func(t *testing.T) {
			s := startRun(t, newTestLiveSessions(t), true)
			first := s.nextRun()

			m := s.mark()
			s.typeLine("s")
			assertStopOffered(t, s, m)
			first.pass()
			second := s.nextRun()
			s.typeLines(answer)

			second.pass()
			s.nextRun().pass()
			if code := s.exitCode(); code != cli.ExitSuccess {
				t.Errorf("exit code = %d, want %d:\n%s", code, cli.ExitSuccess, s.output())
			}
		})
	}
}

func TestRunActions_StopDuringABlock(t *testing.T) {
	for name, answer := range map[string]string{"let finish": "f", "at once": "n"} {
		t.Run(name, func(t *testing.T) {
			s := startRun(t, newTestLiveSessions(t), true)
			s.enterBlock()

			s.typeLine("s")
			s.typeLine(answer)

			assertStopped(t, s, s.exitCode())
			assertCalls(t, s, 1)
		})
	}
}

func TestRunActions_ContinuedSuiteCanBeStoppedToo(t *testing.T) {
	s := startSession(t, newTestLiveSessions(t), true, "continue", fakeSavedID, "--no-report")
	s.nextRun()

	s.typeLine("s")
	s.typeLine("n")

	assertStopped(t, s, s.exitCode())
}

func TestRunActions_JSONFormatKeepsStandardOutputForTheReport(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true, "--format", "json")
	s.enterBlock()

	s.typeLine("s")
	s.typeLine("n")

	assertStopped(t, s, s.exitCode())
	if got := s.stdout.String(); got != "" {
		t.Errorf("standard output holds text although there is no report:\n%s", got)
	}
	// A dropped run's line carries the message too, only the block display
	// gives the tries left.
	if !strings.Contains(s.stderr.String(), blockMessage) || !triesLeft("3").MatchString(s.stderr.String()) {
		t.Errorf("the block is not shown on standard error:\n%s", s.stderr.String())
	}
}

func TestRunActions_WithoutAUser_RidesOutTheBlockAndEndsAfterTheLastTry(t *testing.T) {
	sessions := newTestLiveSessions(t)
	sessions.instantWaits = true
	sessions.runner.autoFail = true

	s := startRun(t, sessions, false)
	code := s.exitCode()

	if code != cli.ExitUnfinished || sessions.ended().Reason != suite.EndBlocked {
		t.Errorf("exit code %d, end %q; want %d and %q", code, sessions.ended().Reason, cli.ExitUnfinished, suite.EndBlocked)
	}
	// The failed launch that started the block and three tries.
	assertCalls(t, s, 4)
	out := s.output()
	if !triesLeft("1").MatchString(out) || !strings.Contains(out, blockMessage) {
		t.Errorf("the block and its tries are not shown:\n%s", out)
	}
	if !strings.Contains(out, "not finished ("+string(suite.EndBlocked)+")") {
		t.Errorf("the user is not told that the suite stopped as blocked:\n%s", out)
	}
	if !strings.Contains(out, "continue "+fakeSavedID) {
		t.Errorf("the user is not told to continue with `continue %s`:\n%s", fakeSavedID, out)
	}
}

func TestRunActions_ClosedInputIsNeverARequestToStop(t *testing.T) {
	sessions := newTestLiveSessions(t)
	s := startRun(t, sessions, true)
	run := s.nextRun()

	s.stdin.Close()
	time.Sleep(settleTime)

	if run.ctx.Err() != nil {
		t.Fatal("closing the input cancelled the run")
	}
	run.pass()
	s.nextRun().pass()
	s.nextRun().pass()
	if code := s.exitCode(); code != cli.ExitSuccess {
		t.Errorf("exit code = %d, want %d:\n%s", code, cli.ExitSuccess, s.output())
	}
}

func TestRunActions_AnswerWithoutAnOpenQuestionDoesNotStop(t *testing.T) {
	for name, declineFirst := range map[string]bool{"never asked": false, "after a declined question": true} {
		t.Run(name, func(t *testing.T) {
			s := startRun(t, newTestLiveSessions(t), true)
			run := s.nextRun()
			if declineFirst {
				m := s.mark()
				s.typeLine("s")
				assertStopOffered(t, s, m)
				s.typeLines("x")
			}

			s.typeLines("n")
			s.typeLines("f")

			if run.ctx.Err() != nil {
				t.Fatal("an answer without a question cancelled the run")
			}
			run.pass()
			s.nextRun().pass()
			s.nextRun().pass()
			if code := s.exitCode(); code != cli.ExitSuccess {
				t.Errorf("exit code = %d, want %d:\n%s", code, cli.ExitSuccess, s.output())
			}
		})
	}
}
