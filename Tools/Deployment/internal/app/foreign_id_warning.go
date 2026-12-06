package app

// foreign_id_warning.go declares the warning for files that carry a catalog agent's numeric id
// without being that agent's deployed copy.

import (
	"fmt"
	"sort"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/logging"
	"mosaic-deploy/internal/plan"
)

// foreignIDEventKind is the log event kind of the foreign-file warning.
const foreignIDEventKind = "foreign-id"

// foreignIDMatch is one rejected id match for an agent the run handles.
type foreignIDMatch struct {
	AgentKey    string // catalog agent key
	NumericID   string // the shared id, verbatim
	ForeignPath string // deployment-root-relative path of the foreign file
	AgentPath   string // the agent's planned target path
}

// collectForeignIDMatches returns one foreignIDMatch per (agent, foreign file) pair: for every
// agent artifact in paths whose agentByKey entry has a non-empty NumericID, every entry of
// index.Lookup(id) not in ev.corroborated(agent.Key, index.Lookup(id)). Includes the
// same-name case. Sorted by ForeignPath, then AgentKey; no duplicates. Nil index -> nil. Pure.
func collectForeignIDMatches(paths plan.PlannedPaths, agentByKey map[string]domain.Agent, index DeployedAgentIndex, ev idMatchEvidence) []foreignIDMatch {
	if index == nil {
		return nil
	}
	var out []foreignIDMatch
	seen := map[foreignIDMatch]bool{}
	for _, p := range paths {
		if p.Ref.Kind != domain.ArtifactAgent {
			continue
		}
		agent, ok := agentByKey[p.Ref.Key]
		if !ok || agent.NumericID == "" {
			continue
		}
		entries := index.Lookup(agent.NumericID)
		accepted := map[string]bool{}
		for _, c := range ev.corroborated(agent.Key, entries) {
			accepted[c.TargetPath] = true
		}
		for _, entry := range entries {
			if accepted[entry.TargetPath] {
				continue
			}
			m := foreignIDMatch{AgentKey: agent.Key, NumericID: agent.NumericID, ForeignPath: entry.TargetPath, AgentPath: p.TargetPath}
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ForeignPath != out[j].ForeignPath {
			return out[i].ForeignPath < out[j].ForeignPath
		}
		return out[i].AgentKey < out[j].AgentKey
	})
	return out
}

// foreignIDWarningText is the user-visible warning for one foreign file.
func foreignIDWarningText(m foreignIDMatch) string {
	return fmt.Sprintf("%s carries id %s of catalog agent %s (target file %s) but has no MOSAIC deploy stamp or manifest record, so it is not treated as that agent's deployed copy",
		m.ForeignPath, m.NumericID, m.AgentKey, m.AgentPath)
}

// recordForeignIDMatches adds one GapForeignIDClash gap per match to s.deps.Todo and returns
// one log event per match, in input order, for ExecRequest.RunEvents. It does NOT call
// s.deps.Logger. Empty input -> no gap, nil events.
func (s *service) recordForeignIDMatches(matches []foreignIDMatch) []logging.Event {
	var events []logging.Event
	for _, m := range matches {
		text := foreignIDWarningText(m)
		s.deps.Todo.AddGap(domain.Gap{Kind: domain.GapForeignIDClash, Subject: m.ForeignPath, Owner: m.AgentKey, Detail: text})
		events = append(events, logging.Event{Level: logging.LevelWarn, Kind: foreignIDEventKind, Subject: m.ForeignPath, Message: text})
	}
	return events
}

// foreignIDRunEvents collects the run's foreign-file clashes, records them in the TODO
// collector and returns the log events for the executor to write into the run's log.
func (s *service) foreignIDRunEvents(paths plan.PlannedPaths, agentByKey map[string]domain.Agent, index DeployedAgentIndex, ev idMatchEvidence) []logging.Event {
	return s.recordForeignIDMatches(collectForeignIDMatches(paths, agentByKey, index, ev))
}
