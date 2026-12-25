package suitesession_test

// The fake world of the session tests: suite files, subject agents, harnesses
// and runs, all held in memory and changed by the tests between sessions.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/suitesession"
)

const (
	harnessA = "claude-code"
	harnessB = "opencode-v2"
	modelA   = "model-a"
)

// testDef is one test as the current files describe it.
type testDef struct {
	name        string
	version     int
	fingerprint string
	reps        int
	timeout     time.Duration
	passRate    float64
}

func newTestDef(name string, reps int) testDef {
	return testDef{name: name, version: 1, fingerprint: name + "-fp1", reps: reps,
		timeout: time.Minute, passRate: 0.5}
}

// runOutcome is how one fake run ends.
type runOutcome int

const (
	runPasses runOutcome = iota
	runFailsToLaunch
	runTimesOut
	runCancelled
)

// recordedRun is one run the fake runner was asked for.
type recordedRun struct {
	key      domain.RunKey
	config   suitesession.HarnessConfig
	settings domain.RunSettings
	model    string
}

type world struct {
	mu sync.Mutex

	orchestrator   string // fingerprint of the subject agent
	harnessVersion string
	harnesses      map[string]bool
	suites         map[string][]testDef // by base name of the suite file
	invalid        string               // non-empty: validation fails with this message
	partialInvalid string               // non-empty: an error diagnostic, the plan is still built
	factoryErr     error                // returned by the harness factory
	printErr       error                // returned by Fingerprints.Agents
	testPrintErr   string               // test whose fingerprint cannot be computed

	printRoots []string // fixture root of every test fingerprint asked for

	runs []recordedRun
	// onRun decides how the nth run (from 1) of the world ends. Nil: it passes.
	onRun func(ctx context.Context, key domain.RunKey, nth int) runOutcome
}

func newWorld() *world {
	return &world{
		orchestrator:   "orchestrator-fp1",
		harnessVersion: "1.0",
		harnesses:      map[string]bool{harnessA: true, harnessB: true},
		suites: map[string][]testDef{
			"main.suite.yaml":  {newTestDef("alpha", 2), newTestDef("beta", 2)},
			"other.suite.yaml": {newTestDef("gamma", 2)},
		},
	}
}

// change applies f to the world while no run is recorded concurrently.
func (w *world) change(f func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	f()
}

// editTest changes one test of a suite.
func (w *world) editTest(suiteFile, name string, f func(*testDef)) {
	w.change(func() {
		tests := slices.Clone(w.suites[suiteFile])
		for i := range tests {
			if tests[i].name == name {
				f(&tests[i])
			}
		}
		w.suites[suiteFile] = tests
	})
}

// changeTest is an edit of the test definition: new version and fingerprint.
func (w *world) changeTest(suiteFile, name string) {
	w.editTest(suiteFile, name, func(d *testDef) {
		d.version++
		d.fingerprint = fmt.Sprintf("%s-fp%d", name, d.version)
	})
}

func (w *world) allRuns() []recordedRun {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.runs)
}

func (w *world) runCount() int { return len(w.allRuns()) }

// runNames returns "test/rep" for every run from index from on.
func (w *world) runNames(from int) []string {
	out := []string{}
	for _, r := range w.allRuns()[from:] {
		out = append(out, fmt.Sprintf("%s/%d", r.key.TestName, r.key.RunNumber))
	}
	return out
}

func (w *world) factory(cfg suitesession.HarnessConfig) (suitesession.Harness, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.factoryErr != nil {
		return suitesession.Harness{}, w.factoryErr
	}
	return suitesession.Harness{
		Runner:    &fakeRunner{world: w, config: cfg},
		Preflight: w.preflight,
	}, nil
}

func (w *world) preflight(in preflight.Input) (preflight.Plan, authoring.Report) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var rep authoring.Report
	problem := w.invalid
	if !w.harnesses[in.HarnessID] {
		problem = "harness " + in.HarnessID + " is not available"
	}
	defs, ok := w.suites[filepath.Base(in.SuitePath)]
	if !ok {
		problem = "suite file not found"
	}
	if problem != "" {
		rep.Add(authoring.Diagnostic{Severity: authoring.SeverityError, Code: "invalid", Path: in.SuitePath, Message: problem})
		return preflight.Plan{}, rep
	}
	if w.partialInvalid != "" {
		rep.Add(authoring.Diagnostic{Severity: authoring.SeverityError, Code: "invalid", Path: in.SuitePath, Message: w.partialInvalid})
	}
	plan := preflight.Plan{
		Suite:         domain.TestSuite{ID: trimSuiteName(in.SuitePath)},
		CatalogFolder: in.CatalogFolder,
	}
	for i, d := range defs {
		if len(in.Overrides.TestIDs) > 0 && !slices.Contains(in.Overrides.TestIDs, d.name) {
			continue
		}
		plan.Tests = append(plan.Tests, resolve(d, i+1, in.Overrides))
	}
	return plan, rep
}

func trimSuiteName(path string) string {
	base := filepath.Base(path)
	return base[:len(base)-len(".suite.yaml")]
}

func resolve(d testDef, numericID int, o preflight.Overrides) preflight.ResolvedTest {
	reps, rate, timeout := d.reps, d.passRate, d.timeout
	if o.Repetitions != nil {
		reps = *o.Repetitions
	}
	if o.Timeout != nil {
		timeout = *o.Timeout
	}
	return preflight.ResolvedTest{
		Definition: domain.TestDefinition{
			Name: d.name, NumericID: numericID, Version: d.version,
			Description: "test " + d.name, Layer: domain.LayerSubagent,
		},
		Settings: domain.RunSettings{Repetitions: &reps, PassRate: &rate, Timeout: &timeout, TurnLimit: o.TurnLimit},
		Models:   domain.ModelSelection{Subject: o.SubjectModel},
	}
}

// Agents implements suitesession.Fingerprints.
func (w *world) Agents(context.Context, string, string, []preflight.ResolvedTest) (map[string]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.printErr != nil {
		return nil, w.printErr
	}
	return map[string]string{"orchestrator": w.orchestrator}, nil
}

// Test implements suitesession.Fingerprints.
func (w *world) Test(t preflight.ResolvedTest, _, fixtureRoot string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.printRoots = append(w.printRoots, fixtureRoot)
	if t.Definition.Name == w.testPrintErr {
		return "", errors.New("cannot read the files of " + t.Definition.Name)
	}
	for _, defs := range w.suites {
		for _, d := range defs {
			if d.name == t.Definition.Name {
				return d.fingerprint, nil
			}
		}
	}
	return "", fmt.Errorf("unknown test %s", t.Definition.Name)
}

type fakeRunner struct {
	world  *world
	config suitesession.HarnessConfig
}

func (r *fakeRunner) Run(ctx context.Context, key domain.RunKey, t preflight.ResolvedTest, eval domain.AttemptEvaluator) (domain.TestResult, error) {
	w := r.world
	w.mu.Lock()
	w.runs = append(w.runs, recordedRun{key: key, config: r.config, settings: t.Settings, model: t.Models.Subject})
	nth, onRun, version := len(w.runs), w.onRun, w.harnessVersion
	w.mu.Unlock()

	outcome := runPasses
	if onRun != nil {
		outcome = onRun(ctx, key, nth)
	}
	return eval(evidenceFor(key, t, outcome, r.config.HarnessID, version)), nil
}

func evidenceFor(key domain.RunKey, t preflight.ResolvedTest, outcome runOutcome, harnessID, version string) domain.RunEvidence {
	ev := domain.RunEvidence{
		Key:                   key,
		Definition:            t.Definition,
		HarnessID:             harnessID,
		HarnessVersion:        version,
		SubjectModel:          t.Models.Subject,
		ObservedSubjectModels: domain.ObservedModelEvidence{Models: []string{t.Models.Subject}},
		SubjectResult:         domain.SubjectResult{Disposition: domain.DispositionCompleted},
	}
	switch outcome {
	case runFailsToLaunch:
		ev.SubjectResult = domain.SubjectResult{Disposition: domain.DispositionSpawnFailed, ExitCode: 1, Stderr: "harness: exit status 1"}
		ev.ObservedSubjectModels = domain.ObservedModelEvidence{}
	case runTimesOut:
		ev.SubjectResult = domain.SubjectResult{Disposition: domain.DispositionTimedOut, RawOutput: "partial reply", Stderr: "slow"}
	case runCancelled:
		ev.SubjectResult = domain.SubjectResult{Disposition: domain.DispositionSpawnFailed, Cancelled: true}
	}
	return ev
}
