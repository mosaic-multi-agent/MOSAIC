package deploy

// item_record.go completes the action record of a plan item with the fields that depend on
// where the item's file lives and why it was skipped.

import (
	"path/filepath"

	"mosaic-deploy/internal/domain"
)

// skipGapDetail is the "Skipped files" detail for a skipped item: its SkipReason when it has
// one, else the local-modification text.
func skipGapDetail(item domain.PlanItem) string {
	if item.SkipReason != "" {
		return item.SkipReason
	}
	return "file was locally modified and the user chose to skip it"
}

// completeRecord adds the skip reason to a skipped record, and makes a record of an item that
// wrote nothing (unchanged or skipped) name the file on disk when that is not the target path.
func completeRecord(ar *domain.ActionRecord, item domain.PlanItem, deployRoot string, dryRun bool) {
	if ar.Taken == domain.TakenSkipped {
		ar.Reason = item.SkipReason
	}
	if item.ExistingPath == "" || ar.Taken != domain.TakenUnchanged {
		return
	}
	if dryRun {
		ar.TargetPath = item.ExistingPath
		return
	}
	ar.TargetPath = filepath.Join(deployRoot, item.ExistingPath)
}

// failedAgentGap is the "Skipped files" gap of an agent whose write failed, for requests that
// list failed agents.
func failedAgentGap(req ExecRequest, ar domain.ActionRecord, item domain.PlanItem) (domain.Gap, bool) {
	if !req.ListFailedAgents || ar.Taken != domain.TakenFailed || item.Ref.Kind != domain.ArtifactAgent {
		return domain.Gap{}, false
	}
	return domain.Gap{
		Kind:    domain.GapSkippedFile,
		Subject: item.Ref.Key,
		Detail:  "not deployed: writing the agent failed: " + ar.Err,
	}, true
}

// keptEntry returns the manifest record of an unchanged item whose file sits under another
// name than its target path. Reconciliation drops that record because nothing exists at the
// recorded path; an item that is only being kept must not lose it.
func keptEntry(ar domain.ActionRecord, item domain.PlanItem, recorded domain.Manifest) (domain.ManifestEntry, bool) {
	if ar.Taken != domain.TakenUnchanged || item.ExistingPath == "" {
		return domain.ManifestEntry{}, false
	}
	return recorded.LookupAt(item.Ref, item.TargetPath)
}
