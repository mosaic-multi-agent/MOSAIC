package domain_test

import (
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

func TestIsCSVFileName(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"runs.csv", true},
		{"out/dir/Runs.CSV", true},
		{"a.csv", true},
		{".csv", false},
		{"out/.csv", false},
		{"runs.txt", false},
		{"runs.csv.bak", false},
		{"runscsv", false},
		{"dir.csv/runs", false},
		{"", false},
	}
	for _, c := range cases {
		if got := domain.IsCSVFileName(c.path); got != c.want {
			t.Errorf("IsCSVFileName(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}
