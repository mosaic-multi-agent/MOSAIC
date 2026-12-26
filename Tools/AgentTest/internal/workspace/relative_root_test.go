package workspace_test

// A sandbox location given as a relative path is resolved once, when the
// manager is built. Its sandboxes keep full paths whatever the process's
// current directory becomes afterwards.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/workspace"
)

const relativeRoot = "sandboxes"

// newTestRelativeManager builds a manager on a relative root from inside a
// fresh directory, then moves elsewhere. It returns the full path the root
// stood for at construction.
func newTestRelativeManager(t *testing.T) (mgr workspace.Manager, fullRoot string) {
	t.Helper()
	t.Chdir(t.TempDir())
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	mgr = workspace.NewManager(relativeRoot, newFakeClock())
	t.Chdir(t.TempDir())
	return mgr, filepath.Join(cwd, relativeRoot)
}

func assertSandboxBelow(t *testing.T, sb domain.Sandbox, fullRoot string) {
	t.Helper()
	if !filepath.IsAbs(sb.Root) || filepath.Dir(sb.Root) != fullRoot {
		t.Errorf("Root = %q, want a full path directly below %q", sb.Root, fullRoot)
	}
	if want := filepath.Join(sb.Root, "subject"); sb.SubjectDir != want || !filepath.IsAbs(sb.SubjectDir) {
		t.Errorf("SubjectDir = %q, want the full path %q", sb.SubjectDir, want)
	}
	if want := filepath.Join(sb.Root, "control"); sb.ControlDir != want || !filepath.IsAbs(sb.ControlDir) {
		t.Errorf("ControlDir = %q, want the full path %q", sb.ControlDir, want)
	}
}

func TestRelativeRoot_CreateResolvesAgainstTheDirectoryAtConstruction(t *testing.T) {
	mgr, fullRoot := newTestRelativeManager(t)

	sb, err := mgr.Create(testKey(t, "relative-create"))

	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	assertSandboxBelow(t, sb, fullRoot)
	for _, dir := range []string{sb.SubjectDir, sb.ControlDir} {
		if _, err := os.Stat(filepath.Join(fullRoot, filepath.Base(sb.Root), filepath.Base(dir))); err != nil {
			t.Errorf("%s was not created below the original root: %v", filepath.Base(dir), err)
		}
	}
}

func TestRelativeRoot_LocateAfterADirectoryChangeReturnsTheSameSandbox(t *testing.T) {
	mgr, fullRoot := newTestRelativeManager(t)
	key := testKey(t, "relative-locate")
	created, err := mgr.Create(key)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Chdir(t.TempDir())

	located, err := mgr.Locate(key)

	if err != nil {
		t.Fatalf("Locate: %v", err)
	}
	assertSandboxBelow(t, located, fullRoot)
	if located != created {
		t.Errorf("Locate = %+v, want the created %+v", located, created)
	}
}

func TestRelativeRoot_ReapReportsFullPaths(t *testing.T) {
	mgr, fullRoot := newTestRelativeManager(t)
	sb, err := mgr.Create(testKey(t, "relative-reap"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	lock, err := json.Marshal(domain.LockInfo{PID: os.Getpid(), AcquiredAt: time.Time{}})
	if err != nil {
		t.Fatalf("encoding the lock: %v", err)
	}
	lockPath := filepath.Join(fullRoot, filepath.Base(sb.Root), "control", domain.LockFileName)
	if err := os.WriteFile(lockPath, lock, 0o644); err != nil {
		t.Fatalf("writing the lock: %v", err)
	}

	reaped, err := mgr.Reap(workspace.ReapPolicy{DryRun: true})

	if err != nil {
		t.Fatalf("Reap: %v", err)
	}
	want := filepath.Join(fullRoot, filepath.Base(sb.Root))
	if len(reaped) != 1 || reaped[0].Root != want {
		t.Errorf("reaped = %+v, want one with Root %q", reaped, want)
	}
}

func TestAbsoluteRoot_SandboxPathsStayDirectlyBelowIt(t *testing.T) {
	root := t.TempDir()
	mgr := workspace.NewManager(root, newFakeClock())

	sb, err := mgr.Create(testKey(t, "absolute"))

	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	assertSandboxBelow(t, sb, filepath.Clean(root))
}
