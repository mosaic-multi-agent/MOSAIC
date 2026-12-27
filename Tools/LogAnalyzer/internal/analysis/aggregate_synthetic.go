package analysis

import "mosaic-log-analyzer/internal/domain"

// A turn or invocation_end can name the synthetic model. It still carries real
// information such as status and times, but no model call: its tokens, if any,
// are a sum over the session and belong to no particular model.

// countedUsage returns the model under which the usage of a turn or
// invocation_end counts. counts is false when the event names the synthetic
// model and holds no tokens, so that it adds no usage at all.
func countedUsage(model domain.ModelID, usage domain.TokenUsage) (counted domain.ModelID, counts bool) {
	if !model.IsSynthetic() {
		return model, true
	}
	return "", hasTokens(usage)
}

// hasTokens reports whether any token category is above zero.
func hasTokens(u domain.TokenUsage) bool {
	for _, c := range []domain.TokenCount{u.Input, u.Output, u.CacheRead, u.CacheCreation} {
		if c.ValueOr(0) > 0 {
			return true
		}
	}
	return false
}
