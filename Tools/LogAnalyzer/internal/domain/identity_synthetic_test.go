package domain_test

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestModelID_IsSynthetic_OnlyTheExactSyntheticModel(t *testing.T) {
	tests := []struct {
		model domain.ModelID
		want  bool
	}{
		{"<synthetic>", true},
		{domain.SyntheticModel, true},
		{"", false},
		{"synthetic", false},
		{"<Synthetic>", false},
		{"<synthetic> ", false},
		{"claude-sonnet-4", false},
	}
	for _, tc := range tests {
		t.Run(string(tc.model), func(t *testing.T) {
			got := tc.model.IsSynthetic()

			if got != tc.want {
				t.Errorf("ModelID(%q).IsSynthetic() = %v, want %v", tc.model, got, tc.want)
			}
		})
	}
}
