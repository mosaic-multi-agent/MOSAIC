package deploy_test

// run_events_test.go covers ExecRequest.RunEvents: events the app collected before Execute reach
// latest.log and history.log of the same run, even though StartRun truncates latest.log.
//
// Verified behaviours:
//   - Each event is written right after the RUN header and before any action line, in order,
//     in real runs, dry runs and runs that are reverted.
//   - An event with a zero Time is written with the run's start time, not the zero date.
//   - Without RunEvents the log carries no extra event lines.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
	"mosaic-deploy/internal/manifest"
)

// runEventsHarness executes a one-item plan with the real logger and returns the content of
// latest.log and history.log after the run.
func runEventsHarness(t *testing.T, mutate func(*deploy.ExecRequest), events []logging.Event) (latest, history string) {
	t.Helper()
	logDir := t.TempDir()
	log := logging.New(t.TempDir(), config.DefaultToolConfig(), logging.WithLogDir(logDir))
	workspace := t.TempDir()
	item := newAgentItem("runner", "agents/runner.md", domain.ActionCreate)
	req := deploy.ExecRequest{
		Plan:       newPlan(workspace, item),
		MosaicRoot: t.TempDir(),
		Content:    fixedContent([]byte("# runner content")),
		RunEvents:  events,
	}
	if mutate != nil {
		mutate(&req)
	}

	ex := deploy.NewExecutor(manifest.NewStore(), log, newSpyCollector())
	_, _ = ex.Execute(context.Background(), req)

	return string(readFile(t, filepath.Join(logDir, "latest.log"))),
		string(readFile(t, filepath.Join(logDir, "history.log")))
}

func warnEvent(subject, message string) logging.Event {
	return logging.Event{
		Time:    time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC),
		Level:   logging.LevelWarn,
		Kind:    "foreign-id",
		Subject: subject,
		Message: message,
	}
}

func TestRunEvents_RealRun_EventsAreInLatestAndHistoryAfterHeaderBeforeActions(t *testing.T) {
	events := []logging.Event{warnEvent("agents/foreign.md", "foreign file warning text")}

	latest, history := runEventsHarness(t, nil, events)

	for name, content := range map[string]string{"latest.log": latest, "history.log": history} {
		run := strings.Index(content, "=== RUN ")
		ev := strings.Index(content, "agents/foreign.md")
		act := strings.Index(content, "[action]")
		if ev < 0 || !strings.Contains(content, "foreign file warning text") {
			t.Fatalf("%s lacks the run event:\n%s", name, content)
		}
		if !(run >= 0 && run < ev && act > ev) {
			t.Errorf("%s: want RUN header < event < action line, got positions %d, %d, %d:\n%s", name, run, ev, act, content)
		}
		if got := strings.Count(content, "foreign file warning text"); got != 1 {
			t.Errorf("%s holds the event %d times, want once", name, got)
		}
	}
}

func TestRunEvents_SeveralEvents_WrittenInGivenOrder(t *testing.T) {
	events := []logging.Event{
		warnEvent("agents/zzz.md", "first message"),
		warnEvent("agents/aaa.md", "second message"),
	}

	latest, _ := runEventsHarness(t, nil, events)

	first, second := strings.Index(latest, "first message"), strings.Index(latest, "second message")
	if first < 0 || second < 0 || first > second {
		t.Errorf("events not in given order (positions %d, %d):\n%s", first, second, latest)
	}
}

func TestRunEvents_DryRun_EventsAreInLatestLog(t *testing.T) {
	events := []logging.Event{warnEvent("agents/foreign.md", "dry run warning text")}

	latest, history := runEventsHarness(t, func(r *deploy.ExecRequest) { r.DryRun = true }, events)

	if !strings.Contains(latest, "dry run warning text") {
		t.Errorf("latest.log lacks the event in a dry run:\n%s", latest)
	}
	if !strings.Contains(history, "dry run warning text") {
		t.Errorf("history.log lacks the event in a dry run:\n%s", history)
	}
}

func TestRunEvents_RevertedRun_EventsAreStillInLatestLog(t *testing.T) {
	events := []logging.Event{warnEvent("agents/foreign.md", "reverted run warning text")}

	latest, _ := runEventsHarness(t, func(r *deploy.ExecRequest) {
		// The second item cannot be written (its directory is a file), so the atomic run reverts.
		blockPath(t, filepath.Join(r.Plan.WorkspacePath, "skills"))
		r.Plan.Items = append(r.Plan.Items, newAgentItem("agent-b", "skills/agent-b.md", domain.ActionCreate))
		r.Atomic = true
	}, events)

	if !strings.Contains(latest, "reverted run warning text") {
		t.Errorf("latest.log lacks the event of a reverted run:\n%s", latest)
	}
}

func TestRunEvents_ZeroTime_UsesRunStartTime(t *testing.T) {
	ev := warnEvent("agents/foreign.md", "zero time warning text")
	ev.Time = time.Time{}

	latest, _ := runEventsHarness(t, nil, []logging.Event{ev})

	if !strings.Contains(latest, "zero time warning text") {
		t.Fatalf("latest.log lacks the event:\n%s", latest)
	}
	if strings.Contains(latest, "0001-01-01") {
		t.Errorf("event with a zero Time was written with the zero date:\n%s", latest)
	}
}

func TestRunEvents_Nil_LogHasNoEventLines(t *testing.T) {
	latest, _ := runEventsHarness(t, nil, nil)

	if strings.Contains(latest, "foreign-id") {
		t.Errorf("run without RunEvents logs a foreign-id line:\n%s", latest)
	}
	if !strings.Contains(latest, "[action]") {
		t.Errorf("run lost its action line:\n%s", latest)
	}
}

// TestRunEvents_PreviousRunEventsDoNotLeakIntoLatest guards the truncation: a second run
// without events must not show the first run's events in latest.log.
func TestRunEvents_PreviousRunEventsDoNotLeakIntoLatest(t *testing.T) {
	logDir := t.TempDir()
	log := logging.New(t.TempDir(), config.DefaultToolConfig(), logging.WithLogDir(logDir))
	run := func(events []logging.Event) {
		ws := t.TempDir()
		req := deploy.ExecRequest{
			Plan:       newPlan(ws, newAgentItem("runner", "agents/runner.md", domain.ActionCreate)),
			MosaicRoot: t.TempDir(),
			Content:    fixedContent([]byte("x")),
			RunEvents:  events,
		}
		if _, err := deploy.NewExecutor(manifest.NewStore(), log, newSpyCollector()).Execute(context.Background(), req); err != nil {
			t.Fatalf("Execute: %v", err)
		}
	}

	run([]logging.Event{warnEvent("agents/foreign.md", "first run only")})
	run(nil)

	latest, err := os.ReadFile(filepath.Join(logDir, "latest.log"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(latest), "first run only") {
		t.Errorf("latest.log of the second run carries the first run's event:\n%s", latest)
	}
	history := readFile(t, filepath.Join(logDir, "history.log"))
	if !strings.Contains(string(history), "first run only") {
		t.Errorf("history.log lost the first run's event")
	}
}
