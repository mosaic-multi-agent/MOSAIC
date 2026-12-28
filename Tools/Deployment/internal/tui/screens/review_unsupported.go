package screens

import "mosaic-deploy/internal/domain"

// unsupportedArtifactLines returns one review line per artifact the plan leaves out because the
// harness does not support it. A plan without any has no section.
func unsupportedArtifactLines(entries []domain.UnsupportedArtifact) []reviewLine {
	if len(entries) == 0 {
		return nil
	}
	lines := make([]reviewLine, 0, len(entries)+1)
	for _, u := range entries {
		lines = append(lines, reviewLine{text: u.Message(), style: "warning"})
	}
	return append(lines, reviewLine{text: "", style: "body"})
}
