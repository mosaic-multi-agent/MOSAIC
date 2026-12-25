package e2e

// Reports of saved suites and the results store: a partial report is refused,
// a report with a run that did not start is stored, and a newer report of the
// same saved suite replaces the stored one.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/cli"
)

// reportFile creates the report of the saved suite id and returns its path.
func reportFile(t *testing.T, w *lasting, id string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report.json")
	if out := w.exec(t, "report", id, "--report-path", path); out.ExitCode != cli.ExitSuccess {
		t.Fatalf("report: exit %d\n%s", out.ExitCode, out.Stderr)
	}
	return path
}

func storedReports(t *testing.T, w *lasting) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(w.Results, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".json") {
			found = append(found, path)
		}
		return err
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("listing the stored reports: %v", err)
	}
	return found
}

func store(t *testing.T, w *lasting, path string) string {
	t.Helper()
	out := w.exec(t, "store", path)
	if out.ExitCode != cli.ExitSuccess {
		t.Fatalf("store: exit %d\n%s", out.ExitCode, out.Stderr)
	}
	return string(out.Stdout)
}

func TestStoredReports_PartialReportIsMarkedAndRefused(t *testing.T) {
	w, id := unfinishedSuite(t)

	text := w.exec(t, "report", id, "--no-report")
	structured := reportOf(t, w.exec(t, "report", id, "--format", "json", "--no-report"))
	said := store(t, w, reportFile(t, w, id))

	if !strings.Contains(string(text.Stdout), "PARTIAL REPORT") {
		t.Errorf("the text report is not marked:\n%s", text.Stdout)
	}
	if !structured.Partial {
		t.Error("the JSON report is not marked partial")
	}
	if !strings.Contains(said, "partial") || len(storedReports(t, w)) != 0 {
		t.Errorf("store said %q and holds %v, want a refusal", said, storedReports(t, w))
	}
}

func TestStoredReports_ARunThatDidNotStartIsStored(t *testing.T) {
	w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
	w.FailSpawnFor = "second"
	w.plan(t, launchPlan{})
	w.exec(t, w.runArgs("--max-concurrent-runs", "1")...)
	path := reportFile(t, w, w.saved(t).Header.ID)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the report: %v", err)
	}
	if !strings.Contains(string(data), `"run_not_started"`) {
		t.Fatalf("the report has no run that did not start:\n%s", data)
	}

	said := store(t, w, path)

	if len(storedReports(t, w)) != 1 {
		t.Errorf("store said %q and holds %v, want the report", said, storedReports(t, w))
	}
}

func TestStoredReports_ASecondReportOfASavedSuiteCountsOnce(t *testing.T) {
	w := newTestLastingWorld(t, "continuable", continuableSuite, effecterTurn())
	w.plan(t, launchPlan{})
	if out := w.exec(t, w.runArgs("--tests", "first")...); out.ExitCode != cli.ExitSuccess {
		t.Fatalf("run: exit %d\n%s", out.ExitCode, out.Stderr)
	}
	id := w.saved(t).Header.ID
	first := reportFile(t, w, id)
	store(t, w, first)
	store(t, w, reportFile(t, w, id)) // the same report once more

	w.edit(t, "first.test.yaml", "Writes one file.", "Writes exactly one file.")
	if out := w.exec(t, "continue", id, "--yes", "--no-report"); out.ExitCode != cli.ExitSuccess {
		t.Fatalf("continue: exit %d\n%s", out.ExitCode, out.Stderr)
	}
	newer := reportFile(t, w, id)
	store(t, w, newer)
	said := store(t, w, first) // the outdated one must not come back

	stored := storedReports(t, w)
	if len(stored) != 1 {
		t.Fatalf("stored reports = %v, want one; store said %q", stored, said)
	}
	got, err := os.ReadFile(stored[0])
	if err != nil {
		t.Fatalf("reading the stored report: %v", err)
	}
	want, err := os.ReadFile(newer)
	if err != nil {
		t.Fatalf("reading the newer report: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("the stored report is not the newer one")
	}
	if out := w.exec(t, "summary"); out.ExitCode != cli.ExitSuccess {
		t.Fatalf("summary: exit %d\n%s", out.ExitCode, out.Stderr)
	}
	version := filepath.Join(w.Results, "Orchestrator", subjectSource)
	// Each file is checked on its own for the counts it carries.
	counts := map[string][]string{
		"user-summary.md":     {"**Reports:** 1", "| continuable-e2e | fake | 2 | 100%"},
		"internal-summary.md": {"**Reports:** 1"},
	}
	for name, texts := range counts {
		data, err := os.ReadFile(filepath.Join(version, name))
		if err != nil {
			t.Fatalf("reading %s: %v", name, err)
		}
		for _, text := range texts {
			if !strings.Contains(string(data), text) {
				t.Errorf("%s does not contain %q:\n%s", name, text, data)
			}
		}
	}
}
