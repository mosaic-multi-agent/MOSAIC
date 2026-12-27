package screens

import (
	"fmt"
	"strconv"
)

// RepetitionRange is the smallest and largest count among a suite's tests.
type RepetitionRange struct {
	Min int
	Max int
}

// String returns "5" when both are equal, else "3-5 (varies by test)".
func (r RepetitionRange) String() string {
	if r.Min == r.Max {
		return strconv.Itoa(r.Min)
	}
	return fmt.Sprintf("%d-%d (varies by test)", r.Min, r.Max)
}

// SuiteRepetitions is what one selected suite runs when no value is entered.
type SuiteRepetitions struct {
	Suite string           // display name
	Range *RepetitionRange // nil: not known
}

// String returns "<suite>: <range>", or "<suite>: not known".
func (s SuiteRepetitions) String() string {
	if s.Range == nil {
		return s.Suite + ": not known"
	}
	return s.Suite + ": " + s.Range.String()
}
