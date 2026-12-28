package domain_test

import (
	"testing"

	"mosaic-deploy/internal/domain"
)

func TestUnsupportedArtifactMessage_NamesKindKeyAndReason(t *testing.T) {
	cases := []struct {
		name  string
		entry domain.UnsupportedArtifact
		want  string
	}{
		{"agent with reason",
			domain.UnsupportedArtifact{Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "alpha"}, Reason: "no agents here"},
			"agent alpha skipped: the harness does not support it (no agents here)"},
		{"skill without reason",
			domain.UnsupportedArtifact{Ref: domain.ArtifactRef{Kind: domain.ArtifactSkill, Key: "notes"}},
			"skill notes skipped: the harness does not support it"},
		{"hook with reason",
			domain.UnsupportedArtifact{Ref: domain.ArtifactRef{Kind: domain.ArtifactHook, Key: "logger"}, Reason: "no hooks"},
			"hook logger skipped: the harness does not support it (no hooks)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.entry.Message(); got != tc.want {
				t.Errorf("Message() = %q, want %q", got, tc.want)
			}
		})
	}
}
