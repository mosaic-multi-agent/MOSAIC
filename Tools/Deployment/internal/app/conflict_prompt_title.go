package app

import "mosaic-deploy/internal/domain"

// localModificationTitle is the conflict prompt title. It names the file on disk; when that is
// not the target path, the target the run would write is added.
func localModificationTitle(item domain.PlanItem) string {
	if item.ExistingPath == "" {
		return "Locally modified file: " + item.TargetPath
	}
	return "Locally modified file: " + item.ExistingPath + " (target: " + item.TargetPath + ")"
}
