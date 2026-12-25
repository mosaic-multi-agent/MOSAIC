package suitesession_test

// A session service over a real saved-suite store and the fake world.

import (
	"context"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitesession"
)

const toolVersion = "9.9.9"

type fakeClock struct{ nanos atomic.Int64 }

func newFakeClock() *fakeClock {
	c := &fakeClock{}
	c.nanos.Store(time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC).UnixNano())
	return c
}

func (c *fakeClock) Now() time.Time          { return time.Unix(0, c.nanos.Load()).UTC() }
func (c *fakeClock) Advance(d time.Duration) { c.nanos.Add(int64(d)) }

type fixture struct {
	world *world
	store *savedsuite.Store
	root  string // store root
	dir   string // where the suite files and workspaces are
	clock *fakeClock
	svc   *suitesession.Service
	// onWait is called during every wait of a block.
	onWait func()
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		world: newWorld(),
		root:  filepath.Join(t.TempDir(), "saved"),
		dir:   t.TempDir(),
		clock: newFakeClock(),
	}
	f.store = savedsuite.NewStore(f.root)
	var ids atomic.Int64
	f.svc = suitesession.New(suitesession.Deps{
		Store:        f.store,
		Fingerprints: f.world,
		Harness:      f.world.factory,
		Clock:        f.clock,
		Wait: func(ctx context.Context, d time.Duration) error {
			if f.onWait != nil {
				f.onWait()
			}
			f.clock.Advance(d)
			return ctx.Err()
		},
		RunID: func(testID string, runNumber, attempt int) string {
			return fmt.Sprintf("%s-r%d-a%d-%d", testID, runNumber, attempt, ids.Add(1))
		},
		ToolVersion: toolVersion,
	})
	return f
}

// guard turns a panic of the service into a failure of the calling test.
func guard(t *testing.T) {
	t.Helper()
	if r := recover(); r != nil {
		t.Fatalf("service panicked: %v", r)
	}
}

func (f *fixture) input(file string, o preflight.Overrides) preflight.Input {
	if o.SubjectModel == "" {
		o.SubjectModel = modelA
	}
	return preflight.Input{
		SuitePath:     filepath.Join(f.dir, file),
		FixtureRoot:   filepath.Join(f.dir, "fixtures"),
		CatalogFolder: filepath.Join(f.dir, "catalog"),
		HarnessID:     harnessA,
		Overrides:     o,
	}
}

// newSuite is a sequential suite of the given file, validated by the service.
func (f *fixture) newSuite(t *testing.T, file string, mods ...func(*suitesession.NewSuite)) suitesession.NewSuite {
	t.Helper()
	ns := suitesession.NewSuite{
		Input:             f.input(file, preflight.Overrides{}),
		WorkspaceRoot:     filepath.Join(f.dir, "ws"),
		Retention:         domain.RetainOnFailure,
		MaxConcurrentRuns: 1,
	}
	for _, m := range mods {
		m(&ns)
	}
	ns.Plan = f.preflight(t, ns.Input)
	return ns
}

func (f *fixture) preflight(t *testing.T, in preflight.Input) preflight.Plan {
	t.Helper()
	defer guard(t)
	plan, rep, err := f.svc.Preflight(in)
	if err != nil || rep.HasErrors() {
		t.Fatalf("preflight: %v %v", err, rep.Diagnostics)
	}
	return plan
}

func withBlock(b domain.BlockSettings) func(*suitesession.NewSuite) {
	return func(ns *suitesession.NewSuite) { ns.Block = b }
}

func withOverrides(o preflight.Overrides) func(*suitesession.NewSuite) {
	return func(ns *suitesession.NewSuite) {
		if o.SubjectModel == "" {
			o.SubjectModel = modelA
		}
		ns.Input.Overrides = o
	}
}

func (f *fixture) tryStart(t *testing.T, suites ...suitesession.NewSuite) (suitesession.Queue, error) {
	t.Helper()
	defer guard(t)
	return f.svc.Start(context.Background(), suites)
}

// start starts the suites and closes the queue when the test ends.
func (f *fixture) start(t *testing.T, suites ...suitesession.NewSuite) suitesession.Queue {
	t.Helper()
	q, err := f.tryStart(t, suites...)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = q.Close() })
	return q
}

func (f *fixture) next(t *testing.T, q suitesession.Queue, o suitesession.RunOptions) (suitesession.Outcome, bool) {
	t.Helper()
	defer guard(t)
	return q.Next(context.Background(), o)
}

// mustNext runs the next suite, which has to exist.
func (f *fixture) mustNext(t *testing.T, q suitesession.Queue, o suitesession.RunOptions) suitesession.Outcome {
	t.Helper()
	out, ok := f.next(t, q, o)
	if !ok {
		t.Fatalf("Next returned no suite to run")
	}
	return out
}

func (f *fixture) suites(t *testing.T, q suitesession.Queue) []suitesession.QueuedSuite {
	t.Helper()
	defer guard(t)
	return q.Suites()
}

func closeQueue(t *testing.T, q suitesession.Queue) {
	t.Helper()
	defer guard(t)
	if err := q.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func (f *fixture) check(t *testing.T, id string, sel suitesession.Selection) (suitesession.Check, error) {
	t.Helper()
	defer guard(t)
	return f.svc.Check(context.Background(), id, sel)
}

func (f *fixture) resume(t *testing.T, id string, sel suitesession.Selection, confirmed ...string) (suitesession.Queue, error) {
	t.Helper()
	defer guard(t)
	q, err := f.svc.Continue(context.Background(), id, sel, confirmed)
	if err == nil {
		t.Cleanup(func() { _ = q.Close() })
	}
	return q, err
}

func (f *fixture) report(t *testing.T, id string) (report.Result, error) {
	t.Helper()
	defer guard(t)
	return f.svc.Report(id)
}

func (f *fixture) mustReport(t *testing.T, id string) report.Result {
	t.Helper()
	r, err := f.report(t, id)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	return r
}

func (f *fixture) delete(t *testing.T, id string) error {
	t.Helper()
	defer guard(t)
	return f.svc.Delete(id)
}

func (f *fixture) list(t *testing.T) []savedsuite.Summary {
	t.Helper()
	defer guard(t)
	l, err := f.svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	return l
}

func (f *fixture) saved(t *testing.T, id string) savedsuite.Suite {
	t.Helper()
	s, err := f.store.Load(id)
	if err != nil {
		t.Fatalf("loading saved suite %q: %v", id, err)
	}
	return s
}

// runSession runs the next suite of q. With stopAfter above 0 the user asks to
// finish during that run of this session.
func (f *fixture) runSession(t *testing.T, q suitesession.Queue, stopAfter int) suitesession.Outcome {
	t.Helper()
	control := suite.NewRunControl()
	if stopAfter > 0 {
		at := f.world.runCount() + stopAfter
		f.world.change(func() {
			f.world.onRun = func(_ context.Context, _ domain.RunKey, nth int) runOutcome {
				if nth == at {
					control.FinishRunning()
				}
				return runPasses
			}
		})
		defer f.world.change(func() { f.world.onRun = nil })
	}
	return f.mustNext(t, q, suitesession.RunOptions{Control: control})
}

// savedAfter saves the suite, runs it until the user stops during the nth run
// (0: to the end) and closes the session.
func (f *fixture) savedAfter(t *testing.T, stopAfter int, mods ...func(*suitesession.NewSuite)) string {
	t.Helper()
	q := f.start(t, f.newSuite(t, "main.suite.yaml", mods...))
	id := f.suites(t, q)[0].SavedSuiteID
	f.runSession(t, q, stopAfter)
	closeQueue(t, q)
	return id
}

// finishSuite continues a saved suite, runs it to its end and closes it.
func (f *fixture) finishSuite(t *testing.T, id string, confirmed ...string) suitesession.Outcome {
	t.Helper()
	q, err := f.resume(t, id, suitesession.Selection{}, confirmed...)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	out := f.runSession(t, q, 0)
	closeQueue(t, q)
	if out.End.Reason != suite.EndComplete {
		t.Fatalf("end = %+v, want complete", out.End)
	}
	return out
}

// reportRuns returns "test/rep" for every run of a report, in report order.
func reportRuns(r report.Result) []string {
	out := []string{}
	for _, tr := range r.Tests {
		for _, run := range tr.Runs {
			out = append(out, fmt.Sprintf("%s/%d", tr.TestName, run.Key.RunNumber))
		}
	}
	return out
}

var allMainRuns = []string{"alpha/1", "alpha/2", "beta/1", "beta/2"}
