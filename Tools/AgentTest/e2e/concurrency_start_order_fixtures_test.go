package e2e

// Loads a shipped concurrency test and plays the dispatches of its parallel
// group through the interception logic, without processes or a harness.
// The shipped definitions are what is under test here, so they are read from
// this tool's tests folder rather than from a copy.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/concurrency"
	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/intercept"
)

const startOrderRunID = "start-order-run"

// startOrderCase is one shipped test and the member whose reply is meant to
// come first.
type startOrderCase struct {
	name         string
	group        string
	repliesFirst string
}

var (
	mixedDependenciesCase   = startOrderCase{"mixed-dependencies", "domains", "Support"}
	eightDomainsCase        = startOrderCase{"eight-domains", "domains", "Reviews"}
	parallelAtTwoLevelsCase = startOrderCase{"parallel-at-two-levels", "stages", "Catalog/Stage-2"}

	startOrderCases = []startOrderCase{mixedDependenciesCase, eightDomainsCase, parallelAtTwoLevelsCase}
)

// startOrderSuite is a loaded test with the members of its parallel group.
type startOrderSuite struct {
	def      domain.TestDefinition
	registry domain.StubRegistry
	required int
	members  []string // labels, in registry order
	stubs    map[string]domain.Stub
}

// memberLabel shortens an output artifact path to the part naming the member,
// such as "Billing" or "Catalog/Stage-2".
func memberLabel(path string) string {
	_, rest, _ := strings.Cut(path, "Domain-")
	rest = strings.TrimSuffix(rest, "/Plan.md")
	return strings.TrimSuffix(rest, "/PlanProgress.md")
}

func readShipped(t *testing.T, file string) authoring.Source {
	t.Helper()
	path := filepath.Join(moduleRoot(t), "tests", "nested-blocks", file)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return authoring.Source{Path: path, Data: data}
}

func loadStartOrderSuite(t *testing.T, c startOrderCase) startOrderSuite {
	t.Helper()
	def, report := authoring.ParseTestDefinition(readShipped(t, c.name+".test.yaml"))
	if report.HasErrors() {
		t.Fatalf("test definition: %v", report)
	}
	registry, report := authoring.ParseStubRegistry(readShipped(t, c.name+".stubs.json"))
	if report.HasErrors() {
		t.Fatalf("stub registry: %v", report)
	}

	expandStartOrderRunID(&registry)
	s := startOrderSuite{def: def, registry: registry, stubs: map[string]domain.Stub{}}
	s.required = def.Assertions.MinConcurrency[c.group]
	identities := map[domain.CollaboratorIdentity]bool{}
	for _, g := range def.ParallelGroups {
		if g.Name == c.group {
			for _, id := range g.Members {
				identities[id] = true
			}
		}
	}
	for _, stub := range registry.Stubs {
		if !identities[stub.Match.Identity] {
			continue
		}
		label := memberLabel(outputArtifactOf(t, stub))
		s.members = append(s.members, label)
		s.stubs[label] = stub
	}
	if s.required < 2 || len(s.members) != s.required {
		t.Fatalf("group %q: required %d, stubbed members %v", c.group, s.required, s.members)
	}
	if _, ok := s.stubs[c.repliesFirst]; !ok {
		t.Fatalf("no member %q among %v", c.repliesFirst, s.members)
	}
	return s
}

// expandStartOrderRunID fills the run ID into the artifact names, as the
// runner does before the interceptor reads a registry.
func expandStartOrderRunID(registry *domain.StubRegistry) {
	for i := range registry.Stubs {
		stub := &registry.Stubs[i]
		stub.Match.Artifact = stub.Match.Artifact.ExpandRunID(startOrderRunID)
		if stub.ReleaseWhen == nil {
			continue
		}
		for k, sel := range stub.ReleaseWhen.Dispatches {
			stub.ReleaseWhen.Dispatches[k] = sel.ExpandRunID(startOrderRunID)
		}
	}
}

func outputArtifactOf(t *testing.T, stub domain.Stub) string {
	t.Helper()
	a := stub.Match.Artifact
	if a.Direction != domain.ArtifactOutput || len(a.Spellings) == 0 {
		t.Fatalf("member stub %+v names no output artifact", stub.Match)
	}
	return a.Spellings[0]
}

// startOrderPlay is one run of the group: the dispatches made so far and the
// replies delivered, in delivery order.
type startOrderPlay struct {
	t            *testing.T
	suite        startOrderSuite
	repliesFirst string
	state        domain.RunState
	records      []domain.LogRecord
	now          time.Time
	held         []string // labels whose reply is not delivered yet
	delivered    []string
	early        []string // delivered before every member was dispatched
	dispatched   int
}

func newStartOrderPlay(t *testing.T, suite startOrderSuite, c startOrderCase) *startOrderPlay {
	t.Helper()
	return &startOrderPlay{
		t:            t,
		suite:        suite,
		repliesFirst: c.repliesFirst,
		state: domain.RunState{
			SchemaVersion:        1,
			TestID:               suite.def.Name,
			RunNumber:            1,
			CollaboratorCounters: map[string]int{},
		},
		now: time.Date(2026, 8, 7, 12, 0, 0, 0, time.UTC),
	}
}

func (p *startOrderPlay) decide(call domain.InterceptedCall) intercept.Decision {
	p.t.Helper()
	p.now = p.now.Add(time.Second)
	d, err := intercept.Decide(intercept.Input{
		Call:     call,
		State:    p.state,
		Registry: p.suite.registry,
		Groups:   p.suite.def.ParallelGroups,
		Now:      p.now,
		RunID:    startOrderRunID,
	})
	if err != nil {
		p.t.Fatalf("Decide(%s): %v", call.Phase, err)
	}
	p.state = p.state.Apply(d.Delta)
	p.records = append(p.records, d.Records...)
	return d
}

// dispatch starts one member and then delivers every reply that is allowed.
func (p *startOrderPlay) dispatch(label string) {
	p.t.Helper()
	stub := p.suite.stubs[label]
	artifact := outputArtifactOf(p.t, stub)
	d := p.decide(domain.InterceptedCall{
		Phase:    domain.PhasePre,
		Identity: stub.Match.Identity,
		Message: domain.TaskMessage{
			AgentInstanceID: label,
			RunID:           startOrderRunID,
			TaskDescription: "do work",
			OutputArtifacts: []string{artifact},
			Extraction:      domain.ExtractionParsed,
		},
		CorrelationToken: label,
	})
	if d.Outcome.Kind != domain.OutcomeAccept {
		p.t.Fatalf("dispatch of %s: outcome %q (%q), want accept", label, d.Outcome.Kind, d.Outcome.HaltReason)
	}
	p.dispatched++
	p.held = append(p.held, label)
	p.releaseAllowed()
}

// releaseAllowed asks for every held reply until none is delivered any more.
// The member meant to reply first is asked last, so any other reply that could
// overtake it is seen to do so.
func (p *startOrderPlay) releaseAllowed() {
	p.t.Helper()
	for progressed := true; progressed; {
		progressed = false
		var ask, last, still []string
		for _, label := range p.held {
			if label == p.repliesFirst {
				last = append(last, label)
			} else {
				ask = append(ask, label)
			}
		}
		for _, label := range append(ask, last...) {
			d := p.decide(domain.InterceptedCall{Phase: domain.PhaseRelease, CorrelationToken: label})
			if d.Outcome.Kind != domain.OutcomeDeliver {
				still = append(still, label)
				continue
			}
			progressed = true
			p.delivered = append(p.delivered, label)
			if p.dispatched < len(p.suite.members) {
				p.early = append(p.early, label)
			}
		}
		p.held = still
	}
}

// peak is the concurrency the run would be measured at.
func (p *startOrderPlay) peak(group string) int {
	peaks, _ := concurrency.Peaks(p.records, p.suite.def.ParallelGroups)
	return peaks[group]
}

// awaitedBy names the members the held reply of label still waits for.
func (p *startOrderPlay) awaitedBy(label string) []string {
	p.t.Helper()
	all := dispatches.FromTracked(p.state.Dispatches)
	for _, tracked := range p.state.Dispatches {
		if tracked.CorrelationToken != label {
			continue
		}
		var names []string
		for _, sel := range dispatches.Missing(tracked.ReleaseWhen, all, startOrderRunID) {
			names = append(names, memberLabel(sel.Artifact.Spellings[0]))
		}
		return names
	}
	p.t.Fatalf("no tracked dispatch for %s", label)
	return nil
}
