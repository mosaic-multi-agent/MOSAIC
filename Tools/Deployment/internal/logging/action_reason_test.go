package logging_test

// action_reason_test.go covers the reason part of an action line.
//
// Verified behaviours:
//   - A record with a Reason is logged with ` reason=` followed by the reason in Go quoted
//     form, in latest.log and history.log, after the error part.
//   - A record without a Reason produces no reason part at all.

import (
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
)

func logActionLine(t *testing.T, ar domain.ActionRecord) (latest, history string) {
	t.Helper()
	logDir := t.TempDir()
	l := logging.New(t.TempDir(), config.DefaultToolConfig(), logging.WithLogDir(logDir))
	l.StartRun(sampleRunContext("run-reason"))
	l.Action(ar)
	l.EndRun(domain.OutcomeSuccess)
	return readSinkFile(t, filepath.Join(logDir, "latest.log")), readSinkFile(t, filepath.Join(logDir, "history.log"))
}

func skippedRecord(reason string) domain.ActionRecord {
	return domain.ActionRecord{
		Ref:        domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "runner"},
		TargetPath: "agents/runner.md",
		Taken:      domain.TakenSkipped,
		Reason:     reason,
	}
}

func TestLoggerAction_RecordWithReason_LineEndsWithQuotedReason(t *testing.T) {
	latest, history := logActionLine(t, skippedRecord(`not deployed: the file said "x"`))

	for name, content := range map[string]string{"latest.log": latest, "history.log": history} {
		want := ` reason="not deployed: the file said \"x\""`
		if !strings.Contains(content, "[action] agent:runner skipped target=agents/runner.md"+want+"\n") {
			t.Errorf("%s lacks the action line with %s:\n%s", name, want, content)
		}
	}
}

func TestLoggerAction_ReasonComesAfterTheErrorPart(t *testing.T) {
	ar := skippedRecord("some reason")
	ar.Err = "boom"

	latest, _ := logActionLine(t, ar)

	errAt, reasonAt := strings.Index(latest, " error=boom"), strings.Index(latest, ` reason="some reason"`)
	if errAt < 0 || reasonAt < 0 || reasonAt < errAt {
		t.Errorf("want the error part before the reason part:\n%s", latest)
	}
}

func TestLoggerAction_RecordWithoutReason_HasNoReasonPart(t *testing.T) {
	latest, _ := logActionLine(t, skippedRecord(""))

	if strings.Contains(latest, "reason=") {
		t.Errorf("action line of a record without a Reason mentions reason=:\n%s", latest)
	}
	if !strings.Contains(latest, "[action] agent:runner skipped target=agents/runner.md\n") {
		t.Errorf("action line is not byte-identical to today's form:\n%s", latest)
	}
}
