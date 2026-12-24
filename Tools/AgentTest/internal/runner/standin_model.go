package runner

import "mosaic-agent-test/internal/domain"

// standInModel is the model name the adapter wants in stand-in agent
// definitions, or empty when it supplies none.
func standInModel(adapter domain.HarnessAdapter) string {
	if src, ok := adapter.(domain.StandInModelSource); ok {
		return src.StandInModel()
	}
	return ""
}
