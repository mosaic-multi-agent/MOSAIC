package analysis

import (
	"slices"

	"mosaic-log-analyzer/internal/domain"
)

// comparedGroup is one group's share of the report, prepared for the comparison.
type comparedGroup struct {
	subagents domain.GroupFigures
	figures   map[string]domain.AgentTypeAcrossRuns // by agent type
	runs      map[string][][]domain.Dispatch        // by agent type, one slice per run that holds it
}

// dispatches lists the group's dispatches of one agent type, run by run.
func (g comparedGroup) dispatches(agentType string) []domain.Dispatch {
	return slices.Concat(g.runs[agentType]...)
}

// CompareGroups compares groups of named runs of r. Pure. It accepts any number of groups.
func CompareGroups(r domain.Report, groups []domain.RunGroup) domain.GroupComparison {
	var out domain.GroupComparison
	compared := make([]comparedGroup, len(groups))
	var all []domain.Dispatch
	for i, group := range groups {
		runs := runsOfGroup(r.Runs, group)
		var subagents []domain.Dispatch
		compared[i], subagents = compareGroup(runs)
		all = append(all, subagents...)
		out.Groups = append(out.Groups, domain.ComparedGroup{
			Name:            group.Name,
			Runs:            len(runs),
			ProvisionalRuns: provisionalCount(runs),
			Subagents:       compared[i].subagents,
		})
	}
	for _, t := range groupByType(all) {
		out.Types = append(out.Types, compareAgentType(t.agentType, compared))
	}
	return out
}

// runsOfGroup keeps the runs the group names, in report order. Unlike a choice of
// runs for the across-runs view, a group without runs stays empty.
func runsOfGroup(runs []domain.RunReport, group domain.RunGroup) []domain.RunReport {
	if len(group.RunIDs) == 0 {
		return nil
	}
	return chosenRuns(runs, group.RunIDs)
}

func provisionalCount(runs []domain.RunReport) int {
	n := 0
	for _, r := range runs {
		if r.Provisional {
			n++
		}
	}
	return n
}

// compareGroup prepares one group's runs and also returns all their dispatches.
func compareGroup(runs []domain.RunReport) (comparedGroup, []domain.Dispatch) {
	g := comparedGroup{
		figures: make(map[string]domain.AgentTypeAcrossRuns),
		runs:    make(map[string][][]domain.Dispatch),
	}
	var all []domain.Dispatch
	for _, r := range runs {
		for _, t := range r.ByAgentType {
			if len(t.Dispatches) == 0 {
				continue
			}
			g.runs[t.AgentType] = append(g.runs[t.AgentType], t.Dispatches)
		}
		all = append(all, runDispatches(r)...)
	}
	for _, f := range buildAcrossRunsByType(runs) {
		g.figures[f.AgentType] = f
	}
	g.subagents = groupFigures(all)
	return g, all
}

// compareAgentType builds one agent type's figures in every group.
func compareAgentType(agentType string, groups []comparedGroup) domain.ComparedAgentType {
	out := domain.ComparedAgentType{
		AgentType:   agentType,
		StatusCodes: typeStatusCodes(agentType, groups),
		Groups:      make([]domain.AgentTypeInGroup, len(groups)),
	}
	byGroup := make([][]domain.Dispatch, len(groups))
	for i, g := range groups {
		byGroup[i] = g.dispatches(agentType)
		if len(byGroup[i]) == 0 {
			continue
		}
		out.Groups[i] = compareTypeInGroup(agentType, g, byGroup[i], out.StatusCodes)
	}
	out.Reasons = buildComparedReasons(byGroup)
	return out
}

// compareTypeInGroup builds the figures of a type the group has dispatches of.
func compareTypeInGroup(agentType string, g comparedGroup, dispatches []domain.Dispatch, codes []string) domain.AgentTypeInGroup {
	figures := g.figures[agentType]
	return domain.AgentTypeInGroup{
		Present: true,
		Figures: figures,
		Spreads: buildStatusSpreads(g.runs[agentType], codes),
		PerDispatchTokens: domain.Ratio{
			Numerator:   presentTokenSum(figures.Figures.Totals.Tokens),
			Denominator: int64(len(dispatches)),
		},
		PerDispatchMoney: moneyStats(dispatches),
		LikelyRework:     buildLikelyReworkShare(dispatches, g.subagents),
		Models:           dispatchModels(dispatches),
		ReasonReturns:    countReasonReturns(dispatches),
	}
}

// buildLikelyReworkShare puts a type's likely rework against the subagent cost of
// its group, using the marks each run carries.
func buildLikelyReworkShare(dispatches []domain.Dispatch, subagents domain.GroupFigures) domain.LikelyReworkShare {
	rework := buildReworkFigures(dispatches).LikelyRework
	base := subagents.Totals.Money
	cost := rework.Totals.Money
	out := domain.LikelyReworkShare{
		Figures:  rework,
		Complete: base.Complete && subagents.MissingUsage == 0,
	}
	if rework.Invocations > 0 {
		out.Complete = out.Complete && cost.Complete && rework.MissingUsage == 0
	}
	if base.Total.State != domain.MoneyKnown || base.Total.Amount.Nanos() == 0 {
		return out
	}
	share := domain.Ratio{Denominator: base.Total.Amount.Nanos()}
	if rework.Invocations > 0 {
		if cost.Total.State != domain.MoneyKnown {
			return out
		}
		share.Numerator = cost.Total.Amount.Nanos()
	}
	out.Share = share
	return out
}

// dispatchModels lists the models the dispatches used. A dispatch without any
// request naming one counts with the model its invocation ended with.
func dispatchModels(dispatches []domain.Dispatch) []domain.ModelID {
	models := make(map[domain.ModelID]bool)
	for _, d := range dispatches {
		for _, m := range d.Models {
			models[m] = true
		}
		if len(d.Models) == 0 && !d.Invocation.Model.IsEmpty() {
			models[d.Invocation.Model] = true
		}
	}
	return sortedModelIDSet(models)
}
