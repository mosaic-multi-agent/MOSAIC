package domain_test

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestReport_RunNames_HoldsOnlyTheNamedRunsThatHaveAName(t *testing.T) {
	r := domain.Report{
		Runs: []domain.RunReport{
			{Run: domain.NamedRun("20260101T000000Z-aaaa"), DisplayName: "baseline"},
			{Run: domain.NamedRun("20260102T000000Z-bbbb")},
		},
		Unattributable: &domain.RunReport{Run: domain.UnattributableRun()},
	}

	got := r.RunNames()

	want := domain.RunNames{"20260101T000000Z-aaaa": "baseline"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RunNames() = %#v, want %#v", got, want)
	}
}

func TestReport_RunNames_IsNilWhenNoRunHasAName(t *testing.T) {
	r := domain.Report{Runs: []domain.RunReport{{Run: domain.NamedRun("20260101T000000Z-aaaa")}}}

	if got := r.RunNames(); got != nil {
		t.Errorf("RunNames() = %#v, want nil", got)
	}
}
