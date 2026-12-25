package e2e

// A world that lasts over several invocations of the command line: an editable
// copy of an authored suite, the saved suites, the results tree, and the real
// session service over the scripted harness.

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/fingerprint"
	"mosaic-agent-test/internal/harness/fake"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitesession"
)

const continuableSuite = "continuable.suite.yaml"

// lasting is the configuration of the world; it is all the command line process
// of a killed session needs, so it travels to that process as JSON.
type lasting struct {
	SuiteDir, SuiteFile       string
	Catalog, Store, Workspace string
	Results                   string
	Turns                     []fake.SubjectTurn
	// FailSpawnFor names a test whose runs cannot be set up.
	FailSpawnFor string
	// Later is how far ahead of the real time the sessions run: every new plan
	// stands for coming back later.
	Later time.Duration
	// SameSecond makes every session start within the same second.
	SameSecond bool
}

// newTestLastingWorld copies the authored scenario testdata/e2e/<name> and prepares the
// environment the scripted subject needs.
func newTestLastingWorld(t *testing.T, name, suiteFile string, turns ...fake.SubjectTurn) *lasting {
	t.Helper()
	root := t.TempDir()
	source := filepath.Join(moduleRoot(t), "testdata", "e2e")
	w := &lasting{
		SuiteDir:  filepath.Join(root, "e2e", name),
		SuiteFile: suiteFile,
		Catalog:   filepath.Join(root, "catalog"),
		Store:     filepath.Join(root, "saved"),
		Workspace: t.TempDir(),
		Results:   filepath.Join(root, "results"),
		Turns:     turns,
	}
	copyTree(t, filepath.Join(source, name), w.SuiteDir)
	copyFile(t, filepath.Join(source, "stub-agent-placeholder.md"), filepath.Join(root, "e2e", "stub-agent-placeholder.md"))
	writeText(t, filepath.Join(w.Catalog, "standin-subject.md"), "The orchestrator under test.\n")

	standin := buildStandinOnPath(t)
	t.Setenv("PATH", filepath.Dir(standin)+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(standinEnv, "1")
	return w
}

// plan makes the launches from now on follow p and returns the folder their log
// is written to.
func (w *lasting) plan(t *testing.T, p launchPlan) string {
	t.Helper()
	p.Dir = t.TempDir()
	w.Later += time.Hour
	w.script(t, standinScript{Launches: &p})
	return p.Dir
}

func (w *lasting) script(t *testing.T, sc standinScript) {
	t.Helper()
	data, err := json.Marshal(sc)
	if err != nil {
		t.Fatalf("encoding the script: %v", err)
	}
	path := filepath.Join(t.TempDir(), "script.json")
	writeText(t, path, string(data))
	t.Setenv(scriptEnvVar, path)
}

// clock is the clock of one session.
func (w *lasting) clock() domain.Clock {
	if w.SameSecond {
		return slowClock{started: time.Now()}
	}
	return shiftedClock{by: w.Later}
}

type shiftedClock struct{ by time.Duration }

func (c shiftedClock) Now() time.Time { return time.Now().Add(c.by) }

// slowClock starts at the same instant in every session and runs twenty times
// slower than real time, so short waits still end.
type slowClock struct{ started time.Time }

func (c slowClock) Now() time.Time {
	return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).Add(time.Since(c.started) / 20)
}

// sessions is the real session service over this world.
func (w *lasting) sessions() *suitesession.Service {
	return suitesession.New(suitesession.Deps{
		Store: savedsuite.NewStore(w.Store),
		Fingerprints: fingerprint.New(fingerprint.Options{
			Deployer: func(_, catalogFolder string) (domain.AgentDeployer, error) {
				return copyDeployer{catalog: catalogFolder}, nil
			},
			ScratchRoot: filepath.Join(w.Workspace, "fingerprint-scratch"),
		}),
		Harness:     w.harness,
		Clock:       w.clock(),
		ToolVersion: "2.1.0",
	})
}

func (w *lasting) options(stdout, stderr *bytes.Buffer) cli.Options {
	return cli.Options{
		Sessions: w.sessions(),
		Preflight: func(in preflight.Input) (preflight.Plan, authoring.Report) {
			return preflight.Validate(in)
		},
		Stdout:          stdout,
		Stderr:          stderr,
		WorkspaceRoot:   w.Workspace,
		FixtureRoot:     w.SuiteDir,
		DefaultHarness:  "fake",
		WriteFile:       lastingFiles{}.WriteFile,
		Store:           storeReports,
		Summary:         summarise,
		TestResultsRoot: w.Results,
	}
}

// exec runs one invocation of the command line.
func (w *lasting) exec(t *testing.T, args ...string) Outcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*scenarioTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := cli.Execute(ctx, args, w.options(&stdout, &stderr))
	if ctx.Err() != nil {
		t.Fatalf("%v did not end in time\nstderr:\n%s", args, stderr.String())
	}
	return Outcome{ExitCode: code, Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), WorkspaceRoot: w.Workspace}
}

// runArgs is `run` over the suite of this world, with extra flags.
func (w *lasting) runArgs(extra ...string) []string {
	args := []string{"run", filepath.Join(w.SuiteDir, w.SuiteFile), "--format", "json",
		"--subject-model", scenarioSubjectModel, "--no-report"}
	return append(args, extra...)
}

// saved returns the only saved suite of the world.
func (w *lasting) saved(t *testing.T) savedsuite.Suite {
	t.Helper()
	store := savedsuite.NewStore(w.Store)
	list, err := store.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("saved suites = %+v, %v; want one", list, err)
	}
	suite, err := store.Load(list[0].ID)
	if err != nil {
		t.Fatalf("loading the saved suite: %v", err)
	}
	return suite
}

// savedRuns maps "test/rep" of every saved repetition to its run ID.
func (w *lasting) savedRuns(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, r := range w.saved(t).Repetitions {
		out[repetitionName(r.TestID, r.Number)] = r.Attempts[len(r.Attempts)-1].Key.RunID
	}
	return out
}

// edit replaces old with new in a file of the copied suite.
func (w *lasting) edit(t *testing.T, file, old, new string) {
	t.Helper()
	path := filepath.Join(w.SuiteDir, file)
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatalf("editing %s: %v, or %q is not in it", file, err, old)
	}
	writeText(t, path, strings.Replace(string(data), old, new, 1))
}

// lastingReport is what these scenarios read of a JSON report.
type lastingReport struct {
	SavedSuiteID string `json:"saved_suite_id"`
	Partial      bool   `json:"partial"`
	Tests        []struct {
		TestName  string             `json:"test_name"`
		Aggregate wireAggregateDoc   `json:"aggregate"`
		Runs      []wireRunReportDoc `json:"runs"`
	} `json:"tests"`
}

func reportOf(t *testing.T, out Outcome) lastingReport {
	t.Helper()
	var doc lastingReport
	if err := json.Unmarshal(out.Stdout, &doc); err != nil {
		t.Fatalf("no report (%v), exit %d\nstdout:\n%s\nstderr:\n%s", err, out.ExitCode, out.Stdout, out.Stderr)
	}
	return doc
}

// runIDs returns the run IDs per test and checks that none appears twice.
func (r lastingReport) runIDs(t *testing.T) map[string][]string {
	t.Helper()
	out, seen := map[string][]string{}, map[string]bool{}
	for _, test := range r.Tests {
		for _, run := range test.Runs {
			if seen[run.Run.RunID] {
				t.Errorf("run %s is in the report twice", run.Run.RunID)
			}
			seen[run.Run.RunID] = true
			out[test.TestName] = append(out[test.TestName], run.Run.RunID)
		}
	}
	return out
}

// requireAllPassed checks a finished report: every test has want passed runs
// and nothing else.
func requireAllPassed(t *testing.T, out Outcome, want map[string]int) lastingReport {
	t.Helper()
	doc := reportOf(t, out)
	if out.ExitCode != cli.ExitSuccess || doc.Partial || len(doc.Tests) != len(want) {
		t.Fatalf("exit %d, partial %v, report:\n%s\nstderr:\n%s", out.ExitCode, doc.Partial, out.Stdout, out.Stderr)
	}
	for _, test := range doc.Tests {
		if len(test.Runs) != want[test.TestName] || test.Aggregate.Counted != want[test.TestName] {
			t.Errorf("test %s: %d runs, %d counted, want %d", test.TestName,
				len(test.Runs), test.Aggregate.Counted, want[test.TestName])
		}
		for _, run := range test.Runs {
			if run.Verdict != "PASS" || run.TerminationReason == "spawn_failed" {
				t.Errorf("test %s: run %+v, want a pass", test.TestName, run)
			}
		}
	}
	return doc
}

func copyTree(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		copyFile(t, path, filepath.Join(to, rel))
		return nil
	})
	if err != nil {
		t.Fatalf("copying %s: %v", from, err)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatalf("copying %s: %v", from, err)
	}
	writeText(t, to, string(data))
}

func writeText(t *testing.T, path, text string) {
	t.Helper()
	if err := (lastingFiles{}).WriteFile(path, []byte(text)); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}
