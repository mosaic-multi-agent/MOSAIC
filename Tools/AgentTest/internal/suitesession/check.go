package suitesession

// Comparison of a saved suite with the current state, and continuing it.

import (
	"context"
	"errors"
	"slices"
	"strings"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
	"mosaic-agent-test/internal/suitecheck"
)

// comparison is a saved suite compared with the current state.
type comparison struct {
	outcome suitecheck.Outcome
	current suitecheck.State
	plan    preflight.Plan // the current plan, possibly empty when not runnable
}

// Check compares a saved suite with the current state.
func (s *Service) Check(ctx context.Context, id string, sel Selection) (result Check, err error) {
	handle, err := s.deps.Store.Open(id)
	if err != nil {
		return Check{}, err
	}
	defer func() { err = errors.Join(err, handle.Close()) }()

	saved := handle.Suite()
	compared, err := s.compare(ctx, saved, sel)
	if err != nil {
		return Check{}, err
	}
	return Check{
		Outcome:   compared.outcome,
		Summary:   summaryOf(saved),
		Remaining: remaining(saved, compared),
	}, nil
}

// Continue opens a saved suite as a queue of one.
func (s *Service) Continue(ctx context.Context, id string, sel Selection, confirmed []string) (Queue, error) {
	handle, err := s.deps.Store.Open(id)
	if err != nil {
		return nil, err
	}
	plan, err := s.prepare(ctx, handle, sel, confirmed)
	if err != nil {
		return nil, errors.Join(err, handle.Close())
	}
	return &queue{service: s, entries: []queueEntry{{handle: handle, plan: plan}}}, nil
}

// prepare checks the suite and restarts the confirmed changed tests. On an
// error the saved suite is unchanged.
func (s *Service) prepare(ctx context.Context, handle *savedsuite.Handle, sel Selection, confirmed []string) (preflight.Plan, error) {
	saved := handle.Suite()
	compared, err := s.compare(ctx, saved, sel)
	if err != nil {
		return preflight.Plan{}, err
	}
	outcome := compared.outcome
	if len(outcome.Refusals) > 0 {
		return preflight.Plan{}, &RefusedError{Refusals: outcome.Refusals}
	}
	unconfirmed := slices.ContainsFunc(outcome.Changed, func(c suitecheck.ChangedTest) bool {
		return !slices.Contains(confirmed, c.ID)
	})
	if unconfirmed {
		return preflight.Plan{}, &ConfirmationError{Changed: outcome.Changed}
	}
	if len(outcome.Changed) == 0 {
		if remaining(saved, compared) == 0 {
			return preflight.Plan{}, ErrNothingToRun
		}
		return compared.plan, nil
	}
	if err := handle.RestartTests(restartPlans(compared), compared.current.Subject); err != nil {
		return preflight.Plan{}, err
	}
	return compared.plan, nil
}

// restartPlans are the current plans of the changed tests.
func restartPlans(c comparison) []savedsuite.TestPlan {
	var plans []savedsuite.TestPlan
	for _, t := range c.plan.Tests {
		id := t.Definition.Name
		if !slices.ContainsFunc(c.outcome.Changed, func(ct suitecheck.ChangedTest) bool { return ct.ID == id }) {
			continue
		}
		i := slices.IndexFunc(c.current.Tests, func(ct suitecheck.Test) bool { return ct.ID == id })
		plans = append(plans, testPlan(t, c.current.Tests[i].Fingerprint))
	}
	return plans
}

// compare determines the current state of a saved suite and compares both.
func (s *Service) compare(ctx context.Context, saved savedsuite.Suite, sel Selection) (comparison, error) {
	header := saved.Header
	current := suitecheck.Subject{Model: header.Subject.Model, HarnessID: header.Subject.HarnessID}
	if sel.SubjectModel != "" {
		current.Model = sel.SubjectModel
	}
	if sel.HarnessID != "" {
		current.HarnessID = sel.HarnessID
	}

	plan, problem := s.currentPlan(header, current)
	// Without a plan, a broken suite says nothing about which tests exist.
	testsKnown := problem == "" || len(plan.Tests) > 0

	result := comparison{plan: plan, current: suitecheck.State{Subject: current}}
	if testsKnown {
		state, err := s.currentState(ctx, saved, current, plan, problem != "")
		if err != nil {
			return comparison{}, err
		}
		result.current = state
		result.outcome = suitecheck.Compare(savedState(header), state, finishedPerTest(saved))
	} else {
		result.outcome.Refusals = suitecheck.CompareSubject(header.Subject, current)
	}
	if problem != "" {
		result.outcome.Refusals = append(result.outcome.Refusals,
			suitecheck.Refusal{Kind: suitecheck.RefusalNotRunnable, Detail: problem})
	}
	return result, nil
}

// currentPlan validates the saved inputs as they are now. problem says why the
// suite cannot run, and is empty when it can.
func (s *Service) currentPlan(header savedsuite.Header, current suitecheck.Subject) (plan preflight.Plan, problem string) {
	inputs := header.Inputs
	harness, err := s.deps.Harness(HarnessConfig{
		HarnessID:     current.HarnessID,
		WorkspaceRoot: header.WorkspaceRoot,
		FixtureRoot:   inputs.FixtureRoot,
		CatalogFolder: inputs.CatalogFolder,
		Retention:     header.Retention,
	})
	if err != nil {
		return preflight.Plan{}, err.Error()
	}
	plan, diagnostics := harness.Preflight(preflight.Input{
		SuitePath:     inputs.SuitePath,
		FixtureRoot:   inputs.FixtureRoot,
		CatalogFolder: inputs.CatalogFolder,
		HarnessID:     current.HarnessID,
		Overrides: preflight.Overrides{
			Timeout:      inputs.Timeout,
			TurnLimit:    inputs.TurnLimit,
			Repetitions:  inputs.Repetitions,
			TestIDs:      inputs.TestIDs,
			SubjectModel: current.Model,
		},
	})
	if !diagnostics.HasErrors() {
		return plan, ""
	}
	var messages []string
	for _, d := range diagnostics.Diagnostics {
		if d.Severity == authoring.SeverityError {
			messages = append(messages, d.Path+": "+d.Message)
		}
	}
	return plan, strings.Join(messages, "; ")
}

// currentState fingerprints the current plan. A fingerprint that cannot be
// computed is an error, unless the suite is refused anyway: then it counts as
// unchanged.
//
// Subject agents are fingerprinted for the saved harness, so that selecting
// another harness is not also reported as changed agent content.
func (s *Service) currentState(ctx context.Context, saved savedsuite.Suite, subject suitecheck.Subject,
	plan preflight.Plan, refused bool) (suitecheck.State, error) {
	header := saved.Header
	catalog := header.Inputs.CatalogFolder
	agents, err := s.deps.Fingerprints.Agents(ctx, header.Subject.HarnessID, catalog, plan.Tests)
	if err != nil && !refused {
		return suitecheck.State{}, err
	}
	subject.Agents = agents
	state := suitecheck.State{Subject: subject}
	for _, t := range plan.Tests {
		print, err := s.deps.Fingerprints.Test(t, catalog, header.Inputs.FixtureRoot)
		if err != nil {
			if !refused {
				return suitecheck.State{}, err
			}
			i := slices.IndexFunc(header.Tests, func(p savedsuite.TestPlan) bool { return p.ID == t.Definition.Name })
			if i >= 0 {
				print = header.Tests[i].Fingerprint
			}
		}
		state.Tests = append(state.Tests, testPlan(t, print).Test)
	}
	return state, nil
}

func savedState(header savedsuite.Header) suitecheck.State {
	state := suitecheck.State{Subject: header.Subject}
	for _, t := range header.Tests {
		state.Tests = append(state.Tests, t.Test)
	}
	return state
}

func finishedPerTest(saved savedsuite.Suite) map[string]int {
	finished := map[string]int{}
	for _, r := range saved.Repetitions {
		finished[r.TestID]++
	}
	return finished
}

// remaining is the number of repetitions to run once the changed tests have
// restarted.
func remaining(saved savedsuite.Suite, c comparison) int {
	finished := finishedPerTest(saved)
	total := 0
	for _, t := range saved.Header.Tests {
		changed := slices.ContainsFunc(c.outcome.Changed, func(ct suitecheck.ChangedTest) bool { return ct.ID == t.ID })
		if !changed {
			total += t.Repetitions - finished[t.ID]
			continue
		}
		i := slices.IndexFunc(c.current.Tests, func(ct suitecheck.Test) bool { return ct.ID == t.ID })
		total += c.current.Tests[i].Repetitions
	}
	return total
}

func summaryOf(saved savedsuite.Suite) savedsuite.Summary {
	header := saved.Header
	summary := savedsuite.Summary{
		ID:        header.ID,
		SuiteID:   header.SuiteID,
		HarnessID: header.Subject.HarnessID,
		Model:     header.Subject.Model,
		SuitePath: header.Inputs.SuitePath,
		StartedAt: header.StartedAt,
		Done:      len(saved.Repetitions),
	}
	for _, t := range header.Tests {
		summary.Planned += t.Repetitions
	}
	return summary
}
