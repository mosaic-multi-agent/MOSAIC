package domain_test

// Tests for the block settings.

import (
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

func TestDefaultBlockSettings(t *testing.T) {
	got := domain.DefaultBlockSettings()

	want := domain.BlockSettings{FailedLaunches: 5, LongestWait: 30 * time.Minute, Tries: 15}
	if got != want {
		t.Errorf("DefaultBlockSettings() = %+v, want %+v", got, want)
	}
}

func TestBlockSettings_Validate_AcceptsTheMinimums(t *testing.T) {
	s := domain.BlockSettings{FailedLaunches: 1, LongestWait: time.Nanosecond, Tries: 1}

	if err := s.Validate(); err != nil {
		t.Errorf("Validate() = %v, want nil", err)
	}
}

func TestBlockSettings_Validate_NamesTheFirstFieldBelowItsMinimum(t *testing.T) {
	cases := map[string]struct {
		settings domain.BlockSettings
		field    string
	}{
		"no failed launches": {domain.BlockSettings{LongestWait: time.Minute, Tries: 1}, "FailedLaunches"},
		"no wait":            {domain.BlockSettings{FailedLaunches: 1, Tries: 1}, "LongestWait"},
		"negative wait":      {domain.BlockSettings{FailedLaunches: 1, LongestWait: -time.Second, Tries: 1}, "LongestWait"},
		"no tries":           {domain.BlockSettings{FailedLaunches: 1, LongestWait: time.Minute}, "Tries"},
		"all below":          {domain.BlockSettings{}, "FailedLaunches"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := tc.settings.Validate()

			if err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Errorf("Validate() = %v, want an error naming %s", err, tc.field)
			}
		})
	}
}
