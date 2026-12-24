package domain_test

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// TestModelSelection_EffectiveStub covers the stand-in model: the name a
// harness supplies wins, and without one the subject's model is used.
func TestModelSelection_EffectiveStub(t *testing.T) {
	cases := []struct {
		name string
		sel  domain.ModelSelection
		want string
	}{
		{"stand-in name wins", domain.ModelSelection{Subject: "subj", StandIn: "stand-in"}, "stand-in"},
		{"no stand-in name falls back to subject", domain.ModelSelection{Subject: "subj"}, "subj"},
		{"stand-in without subject keeps stand-in", domain.ModelSelection{StandIn: "stand-in"}, "stand-in"},
		{"zero value stays empty", domain.ModelSelection{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.sel.EffectiveStub(); got != tc.want {
				t.Errorf("EffectiveStub() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestModelSelection_TierModels pins the one tier-to-model derivation: exactly
// the two AgentTest tiers, the stub tier taking the stand-in name or else the
// subject model.
func TestModelSelection_TierModels(t *testing.T) {
	cases := []struct {
		name string
		sel  domain.ModelSelection
		want map[string]string
	}{
		{
			"stand-in name reaches the stub tier only",
			domain.ModelSelection{Subject: "subj", StandIn: "stand-in"},
			map[string]string{domain.TierTestSubject: "subj", domain.TierTestStub: "stand-in"},
		},
		{
			"stub tier defaults to subject",
			domain.ModelSelection{Subject: "subj"},
			map[string]string{domain.TierTestSubject: "subj", domain.TierTestStub: "subj"},
		},
		{
			"zero value keeps both entries present and empty",
			domain.ModelSelection{},
			map[string]string{domain.TierTestSubject: "", domain.TierTestStub: ""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.sel.TierModels()
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("TierModels() = %v, want %v", got, tc.want)
			}
		})
	}
}
