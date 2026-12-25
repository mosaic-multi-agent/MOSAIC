package cli_test

// The interrupt key and a termination request during a run.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/cli"
)

func TestInterrupt_WithAUser_OpensTheStopQuestionAndKeepsRunning(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	run := s.nextRun()

	m := s.mark()
	s.interrupt()

	assertStopOffered(t, s, m)
	if run.ctx.Err() != nil {
		t.Fatal("the first interrupt cancelled the run, want a question")
	}
	s.typeLines("x")
	run.pass()
	s.nextRun().pass()
	s.nextRun().pass()
	if code := s.exitCode(); code != cli.ExitSuccess {
		t.Errorf("exit code = %d, want %d:\n%s", code, cli.ExitSuccess, s.output())
	}
}

func TestInterrupt_WithAUser_TheAnswerFLetsRunningRunsFinish(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	run := s.nextRun()

	s.interrupt()
	s.typeLines("f")

	if run.ctx.Err() != nil {
		t.Fatal("the running run was cancelled, want it to finish")
	}
	run.pass()
	assertStopped(t, s, s.exitCode())
	assertCalls(t, s, 1)
}

func TestInterrupt_WhileTheQuestionIsOpen_StopsAtOnce(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	s.nextRun()

	s.interrupt()
	s.interrupt()

	assertStopped(t, s, s.exitCode())
}

func TestInterrupt_WhileRunsFinish_StopsAtOnce(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	s.nextRun()
	s.typeLine("s")
	s.typeLines("f")

	s.interrupt()

	assertStopped(t, s, s.exitCode())
}

func TestInterrupt_WithoutAUser_StopsAtOnce(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), false)
	s.nextRun()

	s.interrupt()

	assertStopped(t, s, s.exitCode())
	assertCalls(t, s, 1)
}

func TestInterrupt_AfterTheInputClosed_StopsAtOnce(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	s.nextRun()
	s.stdin.Close()

	time.Sleep(settleTime) // lets the end of the input be noticed
	s.interrupt()

	assertStopped(t, s, s.exitCode())
}

func TestInterrupt_AfterADeclinedQuestion_AsksAgain(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), true)
	run := s.nextRun()
	m := s.mark()
	s.interrupt()
	assertStopOffered(t, s, m)
	s.typeLines("x")

	m = s.mark()
	s.interrupt()

	assertStopOffered(t, s, m)
	if run.ctx.Err() != nil {
		t.Fatal("the interrupt after a declined question cancelled the run, want a question")
	}
	s.typeLines("x")
	run.pass()
	s.nextRun().pass()
	s.nextRun().pass()
	if code := s.exitCode(); code != cli.ExitSuccess {
		t.Errorf("exit code = %d, want %d:\n%s", code, cli.ExitSuccess, s.output())
	}
}

func TestInterrupt_WithoutAUser_DuringABlock_EndsTheWait(t *testing.T) {
	s := startRun(t, newTestLiveSessions(t), false)
	s.enterBlock()

	s.interrupt()

	assertStopped(t, s, s.exitCode())
	assertCalls(t, s, 1)
}
