package app

import "mosaic-deploy/internal/domain"

// withDryRunPlan carries into the summary what the frontends print from the reviewed plan: the
// artifacts it skipped as unsupported and, for a dry run, the plan itself.
func withDryRunPlan(summary domain.RunSummary, dryRun bool, p domain.Plan) domain.RunSummary {
	summary.UnsupportedArtifacts = p.UnsupportedArtifacts
	if dryRun {
		reviewed := p
		summary.DryRunPlan = &reviewed
	}
	return summary
}
