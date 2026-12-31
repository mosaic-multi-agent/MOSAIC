package app_test

import (
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
)

func TestCompareGroups_NeedsAtLeastTwoGroups(t *testing.T) {
	group := func(name string) domain.RunGroup { return domain.RunGroup{Name: name} }
	cases := map[string]struct {
		groups []domain.RunGroup
		ok     bool
	}{
		"none":  {nil, false},
		"one":   {[]domain.RunGroup{group("SCL")}, false},
		"two":   {[]domain.RunGroup{group("SCL"), group("KPA")}, true},
		"three": {[]domain.RunGroup{group("SCL"), group("KPA"), group("Empty")}, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cmp, ok := app.CompareGroups(domain.Report{}, c.groups)

			if ok != c.ok {
				t.Fatalf("ok = %v, want %v", ok, c.ok)
			}
			if !ok {
				return
			}
			if len(cmp.Groups) != len(c.groups) {
				t.Fatalf("groups = %d, want %d", len(cmp.Groups), len(c.groups))
			}
			for i, g := range cmp.Groups {
				if g.Name != c.groups[i].Name {
					t.Errorf("group %d = %q, want %q", i, g.Name, c.groups[i].Name)
				}
			}
		})
	}
}
