package main

// A suite run through the wired service uses the settings saved with it, not the
// ones the process was wired with. As in the other run tests no harness is
// launched, so the suite ends blocked after its workspace has been prepared.

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

const (
	seedName       = "seed.md"
	seededFileName = "seeded.md"
)

// recordingDeployTool is MockDeployTool keeping the arguments of every call.
type recordingDeployTool struct {
	mu    sync.Mutex
	calls [][]string
}

func (r *recordingDeployTool) invoke(ctx context.Context, path string, args []string) ([]byte, []byte, int, error) {
	r.mu.Lock()
	r.calls = append(r.calls, slices.Clone(args))
	r.mu.Unlock()
	return MockDeployTool(ctx, path, args)
}

func (r *recordingDeployTool) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = nil
}

// deploymentSources returns the catalogue folder of every real (not dry-run)
// call since the last reset.
func (r *recordingDeployTool) deploymentSources() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var sources []string
	for _, args := range r.calls {
		if slices.Contains(args, "--dry-run") {
			continue
		}
		source := ""
		if at := slices.Index(args, "--catalog-folder"); at >= 0 && at+1 < len(args) {
			source = args[at+1]
		}
		sources = append(sources, source)
	}
	return sources
}

// writeSeedFixture writes the seed fixture into root.
func writeSeedFixture(t *testing.T, root, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, seedName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeSeedingSuite is writeRunnableSuite with a test that seeds a file from a
// fixture found only in a fixture root.
func writeSeedingSuite(t *testing.T) string {
	t.Helper()
	path := writeRunnableSuite(t)
	definition := filepath.Join(filepath.Dir(path), "greet.test.yaml")
	f, err := os.OpenFile(definition, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("seed_files:\n  - path: " + seededFileName + "\n    ref: " + seedName + "\n"); err != nil {
		t.Fatal(err)
	}
	return path
}

// seededContents returns the content of every seeded file kept below root.
func seededContents(t *testing.T, root string) []string {
	t.Helper()
	var contents []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Name() != seededFileName {
			return err
		}
		data, err := os.ReadFile(path)
		contents = append(contents, strings.TrimSpace(string(data)))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

// runSavedSuite saves s as a queue of one and runs it to its blocked end.
// beforeRun is called between saving and running.
func runSavedSuite(t *testing.T, d Deps, s suitesession.NewSuite, beforeRun func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	queue, err := d.Sessions.Start(ctx, []suitesession.NewSuite{s})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer queue.Close()
	beforeRun()

	outcome, ok := queue.Next(ctx, suitesession.RunOptions{Progress: fakeProgressSink{}})

	if !ok {
		t.Fatal("Next ran no suite")
	}
	if outcome.End.Reason != suite.EndBlocked {
		t.Fatalf("end = %q (%q, %v), want %q", outcome.End.Reason, outcome.End.Message, outcome.End.Err, suite.EndBlocked)
	}
}

func TestBuildDeps_SessionsRunASuiteWithItsSavedSettings(t *testing.T) {
	tool := &recordingDeployTool{}
	d := newTestRunnableDeps(t, t.TempDir(), writeStandinCostTool(t), tool.invoke)
	// No harness executable can be found from here on.
	t.Setenv("PATH", t.TempDir())
	workspaceRoot, fixtureRoot, catalogFolder := t.TempDir(), t.TempDir(), writeSubjectCatalogue(t)
	writeSeedFixture(t, d.FixtureRoot, "of the wired root")
	writeSeedFixture(t, fixtureRoot, "of the saved root")
	in := newTestRunnableInput(t, d)
	in.SuitePath = writeSeedingSuite(t)
	in.FixtureRoot = fixtureRoot
	in.Overrides.CatalogFolder = &catalogFolder
	plan, diagnostics, err := d.Sessions.Preflight(in)
	if err != nil || diagnostics.HasErrors() {
		t.Fatalf("Preflight: %v, %+v", err, diagnostics.Diagnostics)
	}

	runSavedSuite(t, d, suitesession.NewSuite{
		Input:         in,
		Plan:          plan,
		WorkspaceRoot: workspaceRoot,
		Retention:     domain.RetainAlways,
		Block:         domain.BlockSettings{FailedLaunches: 1, Tries: 1, LongestWait: time.Millisecond},
	}, tool.reset)

	// A kept sandbox below the saved root shows workspace root and retention.
	contents := seededContents(t, workspaceRoot)
	if len(contents) == 0 {
		t.Fatalf("no sandbox was kept below the saved workspace root %q", workspaceRoot)
	}
	for _, content := range contents {
		if content != "of the saved root" {
			t.Errorf("seeded content = %q, want that of the saved fixture root", content)
		}
	}
	sources := tool.deploymentSources()
	if len(sources) == 0 {
		t.Fatal("the run deployed nothing")
	}
	for _, source := range sources {
		if source != catalogFolder {
			t.Errorf("deployment sourced from %q, want the saved catalogue %q", source, catalogFolder)
		}
	}
}
