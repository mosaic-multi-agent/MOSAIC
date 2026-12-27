package main

import (
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/tui"
	"mosaic-agent-test/internal/tui/screens"
)

// resolveSuiteDefaults reports what the suite at suitePath runs when the user
// sets nothing. The counts are unknown as a whole when one test's count is, or
// when the suite has no tests.
func resolveSuiteDefaults(suitePath string) (tui.SuiteDefaults, error) {
	tests, err := preflight.SuiteRepetitions(suitePath)
	if err != nil {
		return tui.SuiteDefaults{}, err
	}

	var counts screens.RepetitionRange
	for i, test := range tests {
		if !test.Known {
			return tui.SuiteDefaults{}, nil
		}
		if i == 0 {
			counts = screens.RepetitionRange{Min: test.Count, Max: test.Count}
			continue
		}
		counts.Min = min(counts.Min, test.Count)
		counts.Max = max(counts.Max, test.Count)
	}
	if len(tests) == 0 {
		return tui.SuiteDefaults{}, nil
	}
	return tui.SuiteDefaults{Repetitions: &counts}, nil
}
