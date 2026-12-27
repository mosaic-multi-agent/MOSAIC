package analysis

import (
	"sort"

	"mosaic-log-analyzer/internal/domain"
)

// endGaps notes which quality fields one invocation_end event lacked.
type endGaps struct {
	missingModel bool
	missingUsage bool
}

// instanceSources records what an agent instance's usage_record events supply,
// so the model / token_usage gaps of its invocation_end events can be judged
// once every event has been read.
type instanceSources struct {
	ends        []endGaps // one entry per invocation_end, in stream order
	recordModel bool      // some counted usage_record names a model
	recordUsage bool      // some counted usage_record carries a token_usage key
	// lastRecordModel is the model of the last counted usage_record that is not
	// synthetic; empty without such a record.
	lastRecordModel domain.ModelID
}

// noteEnd remembers the gaps of one invocation_end event for the later decision.
func (s *instanceSources) noteEnd(model domain.ModelID, hasUsage bool) {
	s.ends = append(s.ends, endGaps{
		missingModel: model.IsEmpty(),
		missingUsage: !hasUsage,
	})
}

// noteRecord remembers what a usage_record event supplies for its instance.
func (s *instanceSources) noteRecord(rec *domain.UsageRecordFields) {
	if !rec.Model.IsSynthetic() {
		s.lastRecordModel = rec.Model
	}
	if !rec.Model.IsEmpty() {
		s.recordModel = true
	}
	if rec.HasUsage {
		s.recordUsage = true
	}
}

// postReadFindings raises missing_model / missing_token_usage for every
// invocation_end lacking that field unless one of the same agent instance's
// usage_record events supplies it. The decision is per instance, independent
// of harness and of the order in which events arrived. Output order is stable:
// named runs sorted by ID, then the unattributable bucket; within a run,
// instances sorted by ID, ends in stream order. State is not mutated, so
// repeated calls return the same findings.
func (a *Aggregator) postReadFindings() []domain.Finding {
	runIDs := make([]string, 0, len(a.runs))
	for id := range a.runs {
		runIDs = append(runIDs, id)
	}
	sort.Strings(runIDs)

	var out []domain.Finding
	for _, id := range runIDs {
		out = append(out, instanceFindings(a.runs[id])...)
	}
	if a.unattributable != nil {
		out = append(out, instanceFindings(a.unattributable)...)
	}
	return out
}

// instanceFindings returns the quality findings for one run's agent instances.
func instanceFindings(rs *runState) []domain.Finding {
	ids := make([]domain.AgentInstanceID, 0, len(rs.agents))
	for id := range rs.agents {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	var out []domain.Finding
	for _, id := range ids {
		as := rs.agents[id]
		for _, g := range as.sources.ends {
			if g.missingUsage && !as.sources.recordUsage {
				out = append(out, gapFinding(rs, as, domain.FindingMissingTokenUsage, "invocation_end has no token_usage and the instance has no usage_record with token_usage"))
			}
			if g.missingModel && !as.sources.recordModel {
				out = append(out, gapFinding(rs, as, domain.FindingMissingModel, "invocation_end has no model and the instance has no usage_record naming a model"))
			}
		}
	}
	return out
}

func gapFinding(rs *runState, as *actorState, kind domain.FindingKind, detail string) domain.Finding {
	return domain.Finding{
		Kind:     kind,
		Severity: domain.SeverityWarning,
		Run:      rs.run,
		Actor:    domain.AgentInstance(as.actor.Instance),
		Detail:   detail,
	}
}
