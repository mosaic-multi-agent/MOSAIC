package suitesession

// Running the suites of a started session.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suite"
	"mosaic-agent-test/internal/suitecheck"
)

// queueEntry is one suite of a queue, open for exclusive use.
type queueEntry struct {
	handle *savedsuite.Handle
	plan   preflight.Plan // the validated tests to run
}

type queue struct {
	service *Service
	entries []queueEntry
	next    int
	ended   bool // the session is over: no further suite runs
}

// Suites returns the suites of the queue with their progress.
func (q *queue) Suites() []QueuedSuite {
	suites := make([]QueuedSuite, len(q.entries))
	for i, e := range q.entries {
		suites[i] = queuedSuite(e.handle.Suite())
	}
	return suites
}

// Next runs the next suite.
func (q *queue) Next(ctx context.Context, o RunOptions) (Outcome, bool) {
	if q.ended || q.next >= len(q.entries) {
		return Outcome{}, false
	}
	entry := q.entries[q.next]
	q.next++
	outcome := q.service.run(ctx, entry, o)
	if outcome.End.Reason != suite.EndComplete {
		q.ended = true
	}
	return outcome, true
}

// Close ends the exclusive use of every suite of the queue.
func (q *queue) Close() error {
	q.ended = true
	var errs []error
	for _, e := range q.entries {
		errs = append(errs, e.handle.Close())
	}
	return errors.Join(errs...)
}

// run runs what is left of one suite, saving everything as it happens.
func (s *Service) run(ctx context.Context, entry queueEntry, o RunOptions) Outcome {
	saved := entry.handle.Suite()
	header := saved.Header
	harness, err := s.deps.Harness(HarnessConfig{
		HarnessID:     header.Subject.HarnessID,
		WorkspaceRoot: header.WorkspaceRoot,
		FixtureRoot:   header.Inputs.FixtureRoot,
		CatalogFolder: header.Inputs.CatalogFolder,
		Retention:     header.Retention,
		Progress:      o.Progress,
	})
	if err != nil {
		return s.notStarted(header.ID, saved, err)
	}

	plan := runPlan(entry.plan, header)
	run := suite.New(suite.Options{
		Runner:            harness.Runner,
		Progress:          o.Progress,
		Clock:             s.deps.Clock,
		MaxConcurrentRuns: header.MaxConcurrentRuns,
		RunID:             s.deps.RunID,
		Retention:         header.Retention,
		ToolVersion:       s.deps.ToolVersion,
		Pause:             o.Pause,
		Done:              saved.Repetitions,
		Recorder:          recorder{handle: entry.handle, id: header.ID},
		Control:           o.Control,
		CheckSubject:      s.subjectCheck(header, plan.Tests),
		StartedAt:         header.StartedAt,
		SavedSuiteID:      header.ID,
		Block:             header.Block,
		Wait:              s.deps.Wait,
	})
	// The error is also in End.
	result, _ := run.Run(ctx, plan)
	result.EffectiveRepetitions = header.Inputs.Repetitions
	return Outcome{Suite: queuedSuite(entry.handle.Suite()), Report: result, End: run.End()}
}

// notStarted is the outcome of a suite whose harness cannot be set up, so that
// what its runs would be about cannot be confirmed.
func (s *Service) notStarted(id string, saved savedsuite.Suite, cause error) Outcome {
	result, err := s.Report(id)
	return Outcome{
		Suite:  queuedSuite(saved),
		Report: result,
		End: suite.End{
			Reason: suite.EndSubjectChanged,
			Err:    errors.Join(fmt.Errorf("setting up the harness: %w", cause), err),
		},
	}
}

// subjectCheck fails when the subject is no longer what the saved results are
// about.
func (s *Service) subjectCheck(header savedsuite.Header, tests []preflight.ResolvedTest) func(context.Context) error {
	return func(ctx context.Context) error {
		agents, err := s.deps.Fingerprints.Agents(ctx, header.Subject.HarnessID, header.Inputs.CatalogFolder, tests)
		if err != nil {
			return err
		}
		current := header.Subject
		current.Agents = agents
		if refusals := suitecheck.CompareSubject(header.Subject, current); len(refusals) > 0 {
			return &RefusedError{Refusals: refusals}
		}
		return nil
	}
}

// runPlan is the validated plan in the saved order and with the saved settings.
func runPlan(validated preflight.Plan, header savedsuite.Header) preflight.Plan {
	plan := validated
	plan.CatalogFolder = header.Inputs.CatalogFolder
	plan.Tests = make([]preflight.ResolvedTest, 0, len(header.Tests))
	for _, saved := range header.Tests {
		i := slices.IndexFunc(validated.Tests, func(t preflight.ResolvedTest) bool { return t.Definition.Name == saved.ID })
		if i < 0 {
			continue
		}
		t := validated.Tests[i]
		t.Settings = saved.Settings
		t.Models = domain.ModelSelection{Subject: header.Subject.Model}
		plan.Tests = append(plan.Tests, t)
	}
	return plan
}

func queuedSuite(saved savedsuite.Suite) QueuedSuite {
	summary := summaryOf(saved)
	return QueuedSuite{
		SavedSuiteID: summary.ID,
		SuiteID:      summary.SuiteID,
		SuitePath:    summary.SuitePath,
		Done:         summary.Done,
		Planned:      summary.Planned,
	}
}

// recorder saves into the handle and names the saved suite when that fails.
type recorder struct {
	handle *savedsuite.Handle
	id     string
}

func (r recorder) SaveRepetition(done domain.RepetitionResult) error {
	return r.named(r.handle.SaveRepetition(done))
}

func (r recorder) SaveOutput(output domain.RunOutput) error {
	return r.named(r.handle.SaveOutput(output))
}

func (r recorder) named(err error) error {
	if err != nil {
		return fmt.Errorf("saved suite %s: %w", r.id, err)
	}
	return nil
}
