package preflight_test

// The repetition count of a test comes from the first of these that states
// one: the override, the suite entry, the suite defaults, the test definition.
// Every other setting keeps the definition above the suite.

import (
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
)

func TestValidate_RepetitionOrder(t *testing.T) {
	cases := []struct {
		name       string
		override   *int
		entry      []string
		defaults   []string
		definition []string
		want       int
	}{
		{name: "nothing stated runs once", want: 1},
		{name: "override alone", override: ptr(7), want: 7},
		{name: "suite entry alone", entry: stated(3), want: 3},
		{name: "suite defaults alone", defaults: stated(5), want: 5},
		{name: "definition alone", definition: stated(20), want: 20},
		{name: "suite defaults beat definition", defaults: stated(5), definition: stated(20), want: 5},
		{name: "smaller definition does not beat suite defaults", defaults: stated(5), definition: stated(2), want: 5},
		{name: "suite entry beats definition", entry: stated(3), definition: stated(20), want: 3},
		{name: "suite entry beats suite defaults", entry: stated(3), defaults: stated(5), want: 3},
		{name: "suite entry beats defaults and definition", entry: stated(3), defaults: stated(5), definition: stated(20), want: 3},
		{name: "override beats every level", override: ptr(7), entry: stated(3), defaults: stated(5), definition: stated(20), want: 7},
		{name: "override equal to the definition count applies", override: ptr(20), defaults: stated(5), definition: stated(20), want: 20},
		{name: "override equal to the suite count applies", override: ptr(5), entry: stated(3), defaults: stated(5), want: 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			suitePath := repetitionSuite(t, tc.defaults,
				repetitionTest{name: "one", entry: tc.entry, definition: tc.definition})
			overrides := selectedModels()
			overrides.Repetitions = tc.override

			plan := validatedPlan(t, suitePath, overrides)

			if got := plannedCount(plan.Tests[0]); got != tc.want {
				t.Errorf("repetitions = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestValidate_TestLineBeatsSuiteCountForThatTestOnly(t *testing.T) {
	suitePath := repetitionSuite(t, stated(5),
		repetitionTest{name: "first", definition: stated(20)},
		repetitionTest{name: "second", entry: stated(3), definition: stated(20)},
		repetitionTest{name: "third"},
	)

	plan := validatedPlan(t, suitePath, selectedModels())

	for i, want := range []int{5, 3, 5} {
		if got := plannedCount(plan.Tests[i]); got != want {
			t.Errorf("test %q: repetitions = %d, want %d", plan.Tests[i].Definition.Name, got, want)
		}
	}
}

func TestValidate_OtherSettings_DefinitionStillWinsOverSuite(t *testing.T) {
	suitePath := repetitionSuite(t,
		[]string{"timeout: 10s", "turn_limit: 10", "pass_rate: 0.1", "stop_after_invocations: 10"},
		repetitionTest{
			name:       "one",
			entry:      []string{"timeout: 20s", "turn_limit: 20", "pass_rate: 0.2", "stop_after_invocations: 20"},
			definition: []string{"timeout: 30s", "turn_limit: 30", "pass_rate: 0.3", "stop_after_invocations: 30"},
		})

	plan := validatedPlan(t, suitePath, selectedModels())

	assertOtherSettings(t, plan.Tests[0].Settings, 30*time.Second, 30, 0.3, 30)
}

func TestValidate_OtherSettings_EntryStillWinsOverDefaults(t *testing.T) {
	suitePath := repetitionSuite(t,
		[]string{"timeout: 10s", "turn_limit: 10", "pass_rate: 0.1", "stop_after_invocations: 10"},
		repetitionTest{
			name:  "one",
			entry: []string{"timeout: 20s", "turn_limit: 20", "pass_rate: 0.2", "stop_after_invocations: 20"},
		})

	plan := validatedPlan(t, suitePath, selectedModels())

	assertOtherSettings(t, plan.Tests[0].Settings, 20*time.Second, 20, 0.2, 20)
}

func assertOtherSettings(t *testing.T, got domain.RunSettings, timeout time.Duration, turnLimit int, passRate float64, stopAfter int) {
	t.Helper()
	if got.Timeout == nil || *got.Timeout != timeout {
		t.Errorf("Timeout = %v, want %v", got.Timeout, timeout)
	}
	if got.TurnLimit == nil || *got.TurnLimit != turnLimit {
		t.Errorf("TurnLimit = %v, want %d", got.TurnLimit, turnLimit)
	}
	if got.PassRate == nil || *got.PassRate != passRate {
		t.Errorf("PassRate = %v, want %v", got.PassRate, passRate)
	}
	if got.StopAfterInvocations == nil || *got.StopAfterInvocations != stopAfter {
		t.Errorf("StopAfterInvocations = %v, want %d", got.StopAfterInvocations, stopAfter)
	}
}
