package app

// foreign_id_warning_test.go covers collectForeignIDMatches and recordForeignIDMatches.
//
// Verified behaviours:
//   - A file carrying a handled agent's id that is not corroborated yields one match with the
//     agent key, the shared id, the foreign path and the agent's planned path.
//   - Corroborated files (stamp, manifest record, rename evidence) yield no match; a foreign
//     file next to a stamped copy is still reported.
//   - The same-name foreign file (at the agent's own planned path) is reported.
//   - Agents without a numeric id, and files whose id belongs to an agent outside the run's
//     artifact set, yield no match. A nil index yields none.
//   - Several agents/files are sorted by foreign path, then agent key, without duplicates.
//   - recordForeignIDMatches adds one gap per match to the TODO collector and returns one
//     warn-level event per match in input order, without calling the logger.

import (
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
	"mosaic-deploy/internal/plan"
	"mosaic-deploy/internal/todo"
)

func warnAgent(key, id string) domain.Agent { return domain.Agent{Key: key, NumericID: id} }

func warnPaths(agents ...domain.Agent) plan.PlannedPaths {
	var out plan.PlannedPaths
	for _, a := range agents {
		out = append(out, plan.PlannedPath{
			Ref:        domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: a.Key},
			TargetPath: filepath.Join(evidenceAgentsDir, a.Key+".md"),
		})
	}
	return out
}

func warnAgentMap(agents ...domain.Agent) map[string]domain.Agent {
	m := map[string]domain.Agent{}
	for _, a := range agents {
		m[a.Key] = a
	}
	return m
}

func indexOf(entries ...DeployedAgentEntry) DeployedAgentIndex {
	idx := DeployedAgentIndex{}
	for _, e := range entries {
		idx[e.NumericID] = append(idx[e.NumericID], e)
	}
	return idx
}

func TestCollectForeignIDMatches_UncorroboratedFile_YieldsMatchWithAllFields(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, evidenceAgentID)

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), indexOf(entryAt("other.md", false)), idMatchEvidence{})

	want := foreignIDMatch{
		AgentKey: evidenceAgentKey, NumericID: evidenceAgentID,
		ForeignPath: filepath.Join(evidenceAgentsDir, "other.md"),
		AgentPath:   filepath.Join(evidenceAgentsDir, evidenceAgentKey+".md"),
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("matches = %+v, want [%+v]", got, want)
	}
}

func TestCollectForeignIDMatches_StampedFile_YieldsNoMatch(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, evidenceAgentID)

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), indexOf(entryAt("renamed.md", true)), idMatchEvidence{})

	if len(got) != 0 {
		t.Errorf("matches = %+v, want none for a stamped file", got)
	}
}

func TestCollectForeignIDMatches_FileWithManifestRecord_YieldsNoMatch(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, evidenceAgentID)
	path := filepath.Join(evidenceAgentsDir, "recorded.md")
	ev := evidenceFor(t, evidenceHarness, recordedAt(evidenceAgentKey, path))

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), indexOf(entryAt("recorded.md", false)), ev)

	if len(got) != 0 {
		t.Errorf("matches = %+v, want none for a file with a manifest record", got)
	}
}

func TestCollectForeignIDMatches_RenameEvidenceOnly_YieldsNoMatch(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, evidenceAgentID)
	ev := evidenceFor(t, evidenceHarness, vanishedAt(evidenceAgentKey, filepath.Join(evidenceAgentsDir, "gone.md")))

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), indexOf(entryAt("renamed.md", false)), ev)

	if len(got) != 0 {
		t.Errorf("matches = %+v, want none: the renamed copy is corroborated by the vanished record", got)
	}
}

func TestCollectForeignIDMatches_ForeignFileNextToStampedCopy_OnlyForeignReported(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, evidenceAgentID)
	idx := indexOf(entryAt("foreign.md", false), entryAt("renamed.md", true))

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), idx, idMatchEvidence{})

	if len(got) != 1 || got[0].ForeignPath != filepath.Join(evidenceAgentsDir, "foreign.md") {
		t.Errorf("matches = %+v, want only foreign.md", got)
	}
}

func TestCollectForeignIDMatches_SameNameFileAtPlannedPath_IsReported(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, evidenceAgentID)
	own := evidenceAgentKey + ".md"

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), indexOf(entryAt(own, false)), idMatchEvidence{})

	if len(got) != 1 || got[0].ForeignPath != got[0].AgentPath {
		t.Errorf("matches = %+v, want one with ForeignPath equal to AgentPath", got)
	}
}

func TestCollectForeignIDMatches_AgentWithoutNumericID_YieldsNoMatch(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, "")

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), indexOf(entryAt("other.md", false)), idMatchEvidence{})

	if len(got) != 0 {
		t.Errorf("matches = %+v, want none for an agent without an id", got)
	}
}

func TestCollectForeignIDMatches_IDOfAgentOutsideTheRun_YieldsNoMatch(t *testing.T) {
	defer failOnPanic(t)
	handled := warnAgent(evidenceAgentKey, evidenceAgentID)
	idx := indexOf(DeployedAgentEntry{NumericID: "77", TargetPath: filepath.Join(evidenceAgentsDir, "x.md")})

	got := collectForeignIDMatches(warnPaths(handled), warnAgentMap(handled), idx, idMatchEvidence{})

	if len(got) != 0 {
		t.Errorf("matches = %+v, want none: id 77 belongs to no handled agent", got)
	}
}

func TestCollectForeignIDMatches_NilIndex_YieldsNil(t *testing.T) {
	defer failOnPanic(t)
	a := warnAgent(evidenceAgentKey, evidenceAgentID)

	got := collectForeignIDMatches(warnPaths(a), warnAgentMap(a), nil, idMatchEvidence{})

	if got != nil {
		t.Errorf("matches = %+v, want nil", got)
	}
}

func TestCollectForeignIDMatches_SeveralAgentsAndFiles_SortedByForeignPathThenAgentKey(t *testing.T) {
	defer failOnPanic(t)
	a, b := warnAgent("agent-a", "42"), warnAgent("agent-b", "43")
	idx := indexOf(
		DeployedAgentEntry{NumericID: "42", TargetPath: filepath.Join(evidenceAgentsDir, "z.md")},
		DeployedAgentEntry{NumericID: "42", TargetPath: filepath.Join(evidenceAgentsDir, "m.md")},
		DeployedAgentEntry{NumericID: "43", TargetPath: filepath.Join(evidenceAgentsDir, "m.md")},
	)

	got := collectForeignIDMatches(warnPaths(b, a), warnAgentMap(a, b), idx, idMatchEvidence{})

	want := []string{"m.md/agent-a", "m.md/agent-b", "z.md/agent-a"}
	var have []string
	for _, m := range got {
		have = append(have, filepath.Base(m.ForeignPath)+"/"+m.AgentKey)
	}
	if strings.Join(have, ",") != strings.Join(want, ",") {
		t.Errorf("matches = %v, want %v", have, want)
	}
}

// --- recordForeignIDMatches ---------------------------------------------------------------

// recordingLogger fails the test when the service logs directly: the run's executor owns that.
type recordingLogger struct{ calls int }

func (l *recordingLogger) StartRun(logging.RunContext) { l.calls++ }
func (l *recordingLogger) Event(logging.Event)         { l.calls++ }
func (l *recordingLogger) Action(domain.ActionRecord)  { l.calls++ }
func (l *recordingLogger) EndRun(domain.Outcome)       { l.calls++ }
func (l *recordingLogger) Paths() domain.LogPaths      { return domain.LogPaths{} }
func (l *recordingLogger) Degraded() []error           { return nil }

func sampleMatches() []foreignIDMatch {
	return []foreignIDMatch{
		{AgentKey: "agent-a", NumericID: "42", ForeignPath: ".mosaic/foreign-one.md", AgentPath: ".mosaic/agent-a.md"},
		{AgentKey: "agent-b", NumericID: "43", ForeignPath: ".mosaic/foreign-two.md", AgentPath: ".mosaic/agent-b.md"},
	}
}

func TestRecordForeignIDMatches_AddsOneGapPerMatchAndOneWarnEventPerMatchInOrder(t *testing.T) {
	defer failOnPanic(t)
	todos := &warnSpyTodo{}
	log := &recordingLogger{}
	s := &service{deps: Deps{Todo: todos, Logger: log}}
	matches := sampleMatches()

	events := s.recordForeignIDMatches(matches)

	if len(todos.gaps) != len(matches) {
		t.Fatalf("gaps = %d, want %d", len(todos.gaps), len(matches))
	}
	if len(events) != len(matches) {
		t.Fatalf("events = %d, want %d", len(events), len(matches))
	}
	for i, m := range matches {
		g, e := todos.gaps[i], events[i]
		if g.Kind != domain.GapForeignIDClash || g.Subject != m.ForeignPath || g.Owner != m.AgentKey {
			t.Errorf("gap %d = %+v, want foreign-id-clash for %s owned by %s", i, g, m.ForeignPath, m.AgentKey)
		}
		for _, part := range []string{m.ForeignPath, m.AgentKey, m.NumericID} {
			if !strings.Contains(g.Detail, part) || !strings.Contains(e.Message, part) {
				t.Errorf("match %d: gap detail %q and event message %q must both name %q", i, g.Detail, e.Message, part)
			}
		}
		if e.Level != logging.LevelWarn || e.Subject != m.ForeignPath || e.Kind == "" {
			t.Errorf("event %d = %+v, want warn level with subject %s and a kind", i, e, m.ForeignPath)
		}
	}
	if log.calls != 0 {
		t.Errorf("the service called the logger %d times, want 0", log.calls)
	}
}

func TestRecordForeignIDMatches_NoMatches_NoGapAndNilEvents(t *testing.T) {
	defer failOnPanic(t)
	todos := &warnSpyTodo{}
	s := &service{deps: Deps{Todo: todos, Logger: &recordingLogger{}}}

	events := s.recordForeignIDMatches(nil)

	if len(todos.gaps) != 0 || events != nil {
		t.Errorf("gaps = %v, events = %v, want none", todos.gaps, events)
	}
}

// warnSpyTodo is a todo.Collector that records the gaps added to it.
type warnSpyTodo struct{ gaps []domain.Gap }

func (c *warnSpyTodo) Add(domain.TodoItem)      {}
func (c *warnSpyTodo) AddGap(g domain.Gap)      { c.gaps = append(c.gaps, g) }
func (c *warnSpyTodo) Items() []domain.TodoItem { return nil }
func (c *warnSpyTodo) Groups() []todo.Group     { return nil }
func (c *warnSpyTodo) Empty() bool              { return len(c.gaps) == 0 }
func (c *warnSpyTodo) Reset()                   { c.gaps = nil }
