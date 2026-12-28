package app

// transform_skill_destinations.go decides where each file of a carried skill is written.

import (
	"errors"
	"path"
	"strings"

	"mosaic-deploy/internal/domain"
)

// setSkillDestinations fills sk.Destinations, one path per file. An external target says where
// each file goes, and sk.DestinationDir becomes the deepest folder that contains them all;
// other targets keep the files below sk.DestinationDir. A skill with a file the target does not
// support is marked skipped. Any other failed request is returned.
func setSkillDestinations(target domain.HarnessModule, sk *PlannedSkill) error {
	_, external := target.(domain.ExternalHarnessModule)
	destinations := make([]string, 0, len(sk.Files))
	for _, f := range sk.Files {
		if !external {
			destinations = append(destinations, slashJoin(sk.DestinationDir, f))
			continue
		}
		dest, err := target.TargetPath(domain.TargetPathRequest{
			Kind: domain.ArtifactSkill, Key: sk.Key, FileName: f, Scope: domain.ScopeProject,
		})
		if errors.Is(err, domain.ErrArtifactUnsupported) {
			sk.Action, sk.Skip = PlanSkip, SkipUnsupported
			sk.Reason = "target harness cannot place this skill: " + err.Error()
			return nil
		}
		if err != nil {
			return err
		}
		destinations = append(destinations, dest)
	}
	sk.Destinations = destinations
	if external && len(destinations) > 0 {
		sk.DestinationDir = commonFolder(destinations)
	}
	return nil
}

// commonFolder returns the deepest folder that contains all of the slash paths.
func commonFolder(paths []string) string {
	dir := path.Dir(paths[0])
	for _, p := range paths[1:] {
		for dir != "." && !strings.HasPrefix(p, dir+"/") {
			dir = path.Dir(dir)
		}
	}
	return dir
}
