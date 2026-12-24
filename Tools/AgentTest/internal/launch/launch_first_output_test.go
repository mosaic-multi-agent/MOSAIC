package launch_test

// Tests that the launcher reports the subject's first stdout line, as it
// arrives, through SpawnPlan.OnFirstOutput.

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/launch"
)

// launchCountingFirstOutput launches plan and returns how often the first
// output was reported, with the error the subprocess run ended in.
func launchCountingFirstOutput(t *testing.T, plan domain.SpawnPlan, onFirst func()) (int, error) {
	t.Helper()
	var calls atomic.Int32
	plan.OnFirstOutput = func() {
		calls.Add(1)
		onFirst()
	}
	var runErr error
	dec := func(_ commonharness.Response, err error) (domain.SubjectResult, error) {
		runErr = err
		return domain.SubjectResult{Disposition: domain.DispositionCompleted}, nil
	}
	if _, err := launch.New(dec).Launch(context.Background(), plan); err != nil {
		t.Fatalf("Launch: %v", err)
	}
	return int(calls.Load()), runErr
}

// The helper only ends successfully if it sees the file the callback writes,
// so a report made after the subject ended does not pass.
func TestLaunch_ReportsFirstOutputOnceWhileTheSubjectRuns(t *testing.T) {
	setHelperEnv(t, "lines_await_file")
	seen := filepath.Join(t.TempDir(), "first-output-seen")
	t.Setenv("GO_HELPER_AWAIT_FILE", seen)

	calls, runErr := launchCountingFirstOutput(t, testPlan(t), func() {
		if err := os.WriteFile(seen, nil, 0o644); err != nil {
			t.Errorf("writing %s: %v", seen, err)
		}
	})

	if calls != 1 {
		t.Errorf("first output reported %d times, want once", calls)
	}
	if runErr != nil {
		t.Errorf("subject run: %v, want it to see the report while running", runErr)
	}
}

func TestLaunch_SubjectWithoutOutput_ReportsNoFirstOutput(t *testing.T) {
	setHelperEnv(t, "silent")

	calls, runErr := launchCountingFirstOutput(t, testPlan(t), func() {})

	if runErr != nil {
		t.Fatalf("subject run: %v", runErr)
	}
	if calls != 0 {
		t.Errorf("first output reported %d times, want none", calls)
	}
}
