package domain_test

import (
	"testing"

	"mosaic-deploy/internal/domain"
)

func TestHarnessOption_NoDisplayName_LabelIsTheID(t *testing.T) {
	opt := domain.HarnessOption(domain.HarnessRef{ID: "recorded-only"})

	if opt.ID != "recorded-only" || opt.Label != "recorded-only" {
		t.Errorf("option = %+v, want the id as id and label", opt)
	}
}
