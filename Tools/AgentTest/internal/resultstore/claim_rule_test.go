package resultstore_test

// Tests that the observed model is required only of runs that claim a model
// result, in reports of the current and of the older form.

import "testing"

// newTestUnclaimedRun is a run without an observed model, shaped by opts.
func newTestUnclaimedRun(opts ...runOption) testRun {
	return newTestRun(append([]runOption{withObserved()}, opts...)...)
}

func TestStore_RunWithoutModelClaim_NeedsNoObservedModel(t *testing.T) {
	cases := []struct {
		name string
		run  testRun
	}{
		{"not started", newTestUnclaimedRun(withConditions("run_not_started"), withTermination("spawn_failed"))},
		{"subject never started", newTestUnclaimedRun(withConditions("subject_never_started"))},
		{"tool error", newTestUnclaimedRun(withConditions("infrastructure_fault"), withTermination("infrastructure_stop"))},
		{"not started among other conditions", newTestUnclaimedRun(withConditions("some_other_condition", "run_not_started"))},
		{"spawn failed, conditions absent", newTestUnclaimedRun(withTermination("spawn_failed"), withoutField("conditions"))},
		{"spawn failed, conditions empty", newTestUnclaimedRun(withTermination("spawn_failed"))},
		{"infrastructure stop, conditions empty", newTestUnclaimedRun(withTermination("infrastructure_stop"))},
		{"infrastructure stop, conditions absent", newTestUnclaimedRun(withTermination("infrastructure_stop"), withoutField("conditions"))},
		{"not started, termination reason absent", newTestUnclaimedRun(withConditions("run_not_started"), withoutField("termination_reason"))},
		{"tool error, termination reason absent", newTestUnclaimedRun(withConditions("infrastructure_fault"), withoutField("termination_reason"))},
		{"older form without observed field", newTestRun(withoutField("observed_subject_models"), withConditions("run_not_started"), withTermination("spawn_failed"))},
	}
	for _, tc := range cases {
		for _, order := range []struct {
			name string
			runs []testRun
		}{
			{"first run of the report", []testRun{tc.run, newTestRun()}},
			{"later run", []testRun{newTestRun(), tc.run}},
		} {
			t.Run(tc.name+"/"+order.name, func(t *testing.T) {
				result, _ := storeOne(t, newTestReport(t, reportSpec{tests: [][]testRun{order.runs}}))

				if result.Stored != 1 || result.SkippedUnverifiedModel != 0 {
					t.Errorf("Stored=%d refused=%d, want 1 and 0; entries %+v",
						result.Stored, result.SkippedUnverifiedModel, result.Reports)
				}
			})
		}
	}
}

func TestStore_ModelClaimNotMet_IsRefused(t *testing.T) {
	cases := []struct {
		name string
		runs []testRun
	}{
		{"wrong model in a run that did not start", []testRun{
			newTestRun(),
			newTestRun(withObserved(otherModel), withConditions("run_not_started"), withTermination("spawn_failed")),
		}},
		{"wrong model in a run with a tool error", []testRun{
			newTestRun(),
			newTestRun(withObserved(otherModel), withConditions("infrastructure_fault")),
		}},
		{"finished run without a model", []testRun{newTestRun(), newTestUnclaimedRun()}},
		{"timed out run without a model", []testRun{newTestRun(), newTestUnclaimedRun(withTermination("timed_out"))}},
		{"turn-limited run without a model", []testRun{newTestRun(), newTestUnclaimedRun(withTermination("turn_limit"))}},
		{"early-exit run without a model", []testRun{newTestRun(), newTestUnclaimedRun(withTermination("early_exit"))}},
		{"other condition does not excuse a run", []testRun{newTestRun(), newTestUnclaimedRun(withConditions("some_other_condition"))}},
		{"neither conditions nor termination reason", []testRun{
			newTestRun(),
			newTestUnclaimedRun(withoutField("conditions"), withoutField("termination_reason")),
		}},
		{"older form, finished run without observed field", []testRun{
			newTestRun(), newTestRun(withoutField("observed_subject_models")),
		}},
		{"no verified run at all", []testRun{
			newTestUnclaimedRun(withConditions("run_not_started"), withTermination("spawn_failed")),
			newTestUnclaimedRun(withConditions("infrastructure_fault"), withTermination("infrastructure_stop")),
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, fs := storeOne(t, newTestReport(t, reportSpec{tests: [][]testRun{tc.runs}}))

			assertRefused(t, result, fs)
		})
	}
}

// Older reports lack newer fields; a missing one alone never refuses.
func TestStore_VerifiedRunWithoutConditionsOrTermination_IsStored(t *testing.T) {
	run := newTestRun(withoutField("conditions"), withoutField("termination_reason"))

	result, _ := storeOne(t, newTestReport(t, reportSpec{tests: [][]testRun{{run}}}))

	if result.Stored != 1 || result.SkippedUnverifiedModel != 0 {
		t.Errorf("Stored=%d entries=%+v, want stored", result.Stored, result.Reports)
	}
}
