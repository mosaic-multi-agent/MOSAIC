package app

// ignored_tool_destinations.go warns that tool_destinations entries for an external harness
// have no effect: the harness module owns the tool mapping and never receives them.

import (
	"context"
	"strings"

	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/domain"
)

// warnIgnoredToolDestinations shows one warning when tool-config.yaml or user-config.yaml has
// tool_destinations entries for an external harness among modules. Callers pass every module of
// the run and call it once per run. A configuration that cannot be loaded has no entries here;
// the flow reports the load failure itself where it matters.
func (s *service) warnIgnoredToolDestinations(ctx context.Context, modules ...domain.HarnessModule) {
	var ids []string
	for _, module := range modules {
		if ref := module.Ref(); ref.Tier == domain.TierExternal {
			ids = append(ids, ref.ID)
		}
	}
	if len(ids) == 0 {
		return
	}

	toolCfg, toolErr := s.deps.ToolConfig.Load()
	if toolErr != nil {
		toolCfg.ToolDestinations = nil
	}
	userCfg, userErr := s.deps.UserConfig.Load()
	if userErr != nil {
		userCfg.ToolDestinations = nil
	}

	var files, ignored []string
	named := map[string]bool{}
	for _, source := range []struct {
		file    string
		entries config.ToolDestinationsByHarness
	}{
		{"tool-config.yaml", toolCfg.ToolDestinations},
		{"user-config.yaml", userCfg.ToolDestinations},
	} {
		found := false
		for _, id := range ids {
			if len(source.entries[id]) == 0 {
				continue
			}
			found = true
			if !named[id] {
				named[id] = true
				ignored = append(ignored, id)
			}
		}
		if found {
			files = append(files, source.file)
		}
	}
	if len(files) == 0 {
		return
	}

	s.deps.Interaction.Notify(ctx, domain.Notice{
		Level: domain.NoticeWarning,
		Title: "tool_destinations ignored",
		Message: strings.Join(files, " and ") + ": the tool_destinations entries for " +
			strings.Join(ignored, " and ") + " are ignored, because the external harness module owns the tool mapping",
	})
}
