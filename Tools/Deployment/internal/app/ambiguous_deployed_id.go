package app

// ambiguous_deployed_id.go carries an agent id that two or more corroborated deployed files
// declare from the deployed-state probe to the plan: the probe records the ambiguous agent
// instead of failing, and the plan rewrite turns the agent's item into a skip Deploy decided,
// so the run continues for every other item and the agent is reported like any skip.

import (
	"fmt"
	"path/filepath"
	"strings"

	"mosaic-deploy/internal/domain"
)

// ambiguousDeployedAgent is one agent whose numeric id two or more corroborated deployed
// files declare.
type ambiguousDeployedAgent struct {
	Key         string   // agent key
	NumericID   string   // the shared id, verbatim
	PlannedPath string   // the agent's planned TargetPath (probe and plan key)
	Paths       []string // every corroborated conflicting file, deployment-root-relative, forward-slash separated, index order; len >= 2
}

// ambiguousDeployedAgents maps PlannedPath to its ambiguous agent; nil or empty = none.
type ambiguousDeployedAgents map[string]ambiguousDeployedAgent

// with records agent, planned at plannedPath, as ambiguous between the conflicting index paths
// resolveDeployedPath returned, and returns the (allocated on first use) map.
func (m ambiguousDeployedAgents) with(agent domain.Agent, plannedPath string, conflicting []string) ambiguousDeployedAgents {
	if m == nil {
		m = ambiguousDeployedAgents{}
	}
	paths := make([]string, len(conflicting))
	for i, p := range conflicting {
		paths[i] = filepath.ToSlash(p)
	}
	m[plannedPath] = ambiguousDeployedAgent{Key: agent.Key, NumericID: agent.NumericID, PlannedPath: plannedPath, Paths: paths}
	return m
}

// ambiguousAgentState is the probe state at an ambiguous agent's planned path: present, so the
// agent is never taken for a new one (no create, no model question), and neither foreign nor
// unreadable, since no single file is chosen to describe it.
func ambiguousAgentState() domain.DeployedArtifactState {
	return domain.DeployedArtifactState{Present: true}
}

// skipAmbiguousAgents turns the plan item of every ambiguous agent into a pre-decided skip:
// Action = ActionConflict, SkipReason = a.skipReason(), Stale/Conflict/Reasons/Warnings
// cleared, BackupBeforeWrite = false, ExistingPath = RenamedFrom = "", and preset[TargetPath]
// = DecisionSkip. It removes from p.Removals and p.Replacements every entry whose path is one
// of a.Paths or a.PlannedPath, and from p.Gaps every gap with Owner == a.Key, or with
// Owner == "" and Subject == a.Key (e.g. GapNoModel, unmapped/unknown tool gaps). Other items,
// gaps and plan fields are untouched. An agent with no plan item at a.PlannedPath is a no-op
// (its plan items, removals, replacements, gaps and preset entry are untouched). preset must
// be non-nil.
func skipAmbiguousAgents(p *domain.Plan, amb ambiguousDeployedAgents, preset map[string]domain.ConflictDecision) {
	if len(amb) == 0 {
		return
	}
	for i := range p.Items {
		item := &p.Items[i]
		a, ok := amb[item.TargetPath]
		if !ok || item.Ref.Kind != domain.ArtifactAgent || item.Ref.Key != a.Key {
			continue
		}
		item.Action = domain.ActionConflict
		item.SkipReason = a.skipReason()
		item.Stale, item.Conflict, item.Reasons, item.Warnings = nil, nil, nil, nil
		item.BackupBeforeWrite = false
		item.ExistingPath, item.RenamedFrom = "", ""
		preset[item.TargetPath] = domain.DecisionSkip
		dropAmbiguousAgentPlanEntries(p, a)
	}
}

// dropAmbiguousAgentPlanEntries removes the removals and replacements that touch a's files and
// the planner gaps about a, so nothing renames, deletes or backs up a conflicting file and the
// agent's only TODO entry is its skip.
func dropAmbiguousAgentPlanEntries(p *domain.Plan, a ambiguousDeployedAgent) {
	touched := make(map[string]bool, len(a.Paths)+1)
	touched[filepath.ToSlash(a.PlannedPath)] = true
	for _, path := range a.Paths {
		touched[filepath.ToSlash(path)] = true
	}
	p.Removals = filterKeep(p.Removals, func(r domain.Removal) bool { return !touched[filepath.ToSlash(r.Path)] })
	p.Replacements = filterKeep(p.Replacements, func(r domain.Replacement) bool { return !touched[filepath.ToSlash(r.Path)] })
	p.Gaps = filterKeep(p.Gaps, func(g domain.Gap) bool {
		return g.Owner != a.Key && (g.Owner != "" || g.Subject != a.Key)
	})
}

// filterKeep returns the elements of s for which keep is true, in order; nil when s is nil.
func filterKeep[T any](s []T, keep func(T) bool) []T {
	if s == nil {
		return nil
	}
	out := s[:0:0]
	for _, v := range s {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

// skipReason returns the ambiguous-id reason (see the skip reason text contract): the number
// of files, the id, the agent key, every conflicting path, that Deploy skipped the agent
// without guessing, and how to resolve it.
func (a ambiguousDeployedAgent) skipReason() string {
	return fmt.Sprintf("%d deployed files declare agent id \"%s\" of agent %s: %s; "+
		"Deploy skipped the agent without asking because it does not guess which file is the deployed one; "+
		"to resolve, remove or rename the extra file, or give it its own id",
		len(a.Paths), a.NumericID, a.Key, strings.Join(a.Paths, ", "))
}
