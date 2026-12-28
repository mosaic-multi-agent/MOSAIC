package plan_test

// unmapped_tool_external_test.go verifies the message about a tool without a mapping: for an
// external harness it must not recommend tool_destinations, which its module never receives.

import (
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
)

// unresolvedGap builds a plan in which the module of the given tier gives the outcome for the
// tool "telemetry_upload", and returns the one unmapped-tool gap.
func unresolvedGap(t *testing.T, tier domain.ProvisionTier, outcome domain.ToolOutcome) domain.Gap {
	t.Helper()
	m := newFakeModule()
	m.ref.Tier = tier
	m.ToolsFn = func(domain.ToolRequest) (domain.ToolResult, error) {
		return domain.ToolResult{Resolutions: []domain.ToolResolution{{Generic: "telemetry_upload", Outcome: outcome}}}, nil
	}

	var got []domain.Gap
	for _, g := range buildCreatePlan(t, m).Gaps {
		if g.Kind == domain.GapUnmappedTool && g.Owner == "test-agent" {
			got = append(got, g)
		}
	}

	if len(got) != 1 || got[0].Subject != "telemetry_upload" {
		t.Fatalf("unmapped-tool gaps of test-agent = %+v, want one for telemetry_upload", got)
	}
	return got[0]
}

func TestBuild_UnmappedToolOfExternalHarness_DoesNotRecommendToolDestinations(t *testing.T) {
	gap := unresolvedGap(t, domain.TierExternal, domain.ToolUnmapped)

	if strings.Contains(gap.Detail, "tool_destinations") {
		t.Errorf("Detail %q recommends tool_destinations", gap.Detail)
	}
	for _, want := range []string{"telemetry_upload", "test-agent", "module"} {
		if !strings.Contains(gap.Detail, want) {
			t.Errorf("Detail %q does not mention %q", gap.Detail, want)
		}
	}
}

func TestBuild_UnmappedToolOfOtherTiers_RecommendsToolDestinations(t *testing.T) {
	for _, tier := range []domain.ProvisionTier{domain.TierBuiltin, domain.TierDescriptor} {
		t.Run(string(tier), func(t *testing.T) {
			gap := unresolvedGap(t, tier, domain.ToolUnmapped)

			if !strings.Contains(gap.Detail, "tool_destinations") {
				t.Errorf("Detail %q does not recommend tool_destinations", gap.Detail)
			}
		})
	}
}

func TestBuild_SkippedToolOfExternalHarness_KeepsTheSameMessageAsOtherTiers(t *testing.T) {
	external := unresolvedGap(t, domain.TierExternal, domain.ToolSkipped)
	builtin := unresolvedGap(t, domain.TierBuiltin, domain.ToolSkipped)

	if external.Detail != builtin.Detail {
		t.Errorf("Detail = %q, want %q", external.Detail, builtin.Detail)
	}
}
