package savedsuite_test

import (
	"math"
	"reflect"
	"regexp"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
)

// fillValue sets every exported field below v to a distinct non-zero value, so
// that a field added to a result later is covered without changing the test.
func fillValue(v reflect.Value, n *int) {
	*n++
	if v.Type() == reflect.TypeOf(time.Time{}) {
		v.Set(reflect.ValueOf(baseTime.Add(time.Duration(*n)*time.Second + 123456789)))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString("value-" + itoa(*n))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(*n%100) + 1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(uint64(*n%100) + 1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(*n) + 0.25)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fillValue(v.Elem(), n)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		for i := 0; i < v.Len(); i++ {
			fillValue(v.Index(i), n)
		}
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		key, val := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fillValue(key, n)
		fillValue(val, n)
		v.SetMapIndex(key, val)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				fillValue(v.Field(i), n)
			}
		}
	}
}

func TestLoadReturnsEveryFieldOfASavedRepetition(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 2)))
	var rep domain.RepetitionResult
	n := 0
	fillValue(reflect.ValueOf(&rep).Elem(), &n)
	rep.TestID, rep.Number = "alpha", 1

	saveRepetitions(t, handle, rep)

	want := []domain.RepetitionResult{rep}
	if got := loadSuite(t, store, id).Repetitions; !reflect.DeepEqual(got, want) {
		t.Errorf("loaded repetitions differ\n got: %+v\nwant: %+v", got, want)
	}
	if got := handle.Suite().Repetitions; !reflect.DeepEqual(got, want) {
		t.Errorf("handle repetitions differ\n got: %+v\nwant: %+v", got, want)
	}
}

func TestLoadReturnsOutputThatIsNotValidTextUnchanged(t *testing.T) {
	store, _ := newTestStore(t)
	handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 1)))
	rep := newTestRepetition("alpha", 1)
	rep.Attempts[0].SubjectResult.RawOutput = "raw \xff\xfe bytes\r\n"
	rep.Attempts[0].SubjectResult.Stderr = "\x80 broken \xc3"

	saveRepetitions(t, handle, rep)

	want := []domain.RepetitionResult{rep}
	if got := loadSuite(t, store, id).Repetitions; !reflect.DeepEqual(got, want) {
		t.Errorf("loaded repetitions differ\n got: %#v\nwant: %#v",
			got[0].Attempts[0].SubjectResult, rep.Attempts[0].SubjectResult)
	}
}

func TestLoadReturnsEveryFieldOfTheHeader(t *testing.T) {
	store, _ := newTestStore(t)
	var header savedsuite.Header
	n := 0
	fillValue(reflect.ValueOf(&header).Elem(), &n)
	header.ID = ""

	handle, id := newTestSuite(t, store, header)
	closeHandle(t, handle)

	want := header
	want.ID = id
	if got := loadSuite(t, store, id).Header; !reflect.DeepEqual(got, want) {
		t.Errorf("loaded header differs\n got: %+v\nwant: %+v", got, want)
	}
}

func TestCreateReturnsSuitesInHeaderOrderWithUsableUniqueIDs(t *testing.T) {
	store, _ := newTestStore(t)
	first := newTestHeader(newTestPlan("alpha", 1))
	second := newTestHeader(newTestPlan("alpha", 1))
	first.SuiteID, second.SuiteID = "first", "second"

	handles, err := store.Create([]savedsuite.Header{first, second})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(handles) != 2 {
		t.Fatalf("got %d handles, want 2", len(handles))
	}
	for _, h := range handles {
		t.Cleanup(func() { _ = h.Close() })
	}

	a, b := handles[0].Suite().Header, handles[1].Suite().Header
	if a.SuiteID != "first" || b.SuiteID != "second" {
		t.Errorf("suite order = %q, %q", a.SuiteID, b.SuiteID)
	}
	usable := regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)
	if !usable.MatchString(a.ID) || !usable.MatchString(b.ID) || a.ID == b.ID {
		t.Errorf("IDs = %q, %q; want two different folder- and argument-safe IDs", a.ID, b.ID)
	}
}

func TestCreateLeavesNoSuiteWhenOneCannotBeSaved(t *testing.T) {
	store, _ := newTestStore(t)
	good := newTestHeader(newTestPlan("alpha", 1))
	bad := newTestHeader(newTestPlan("beta", 1))
	nan := math.NaN()
	bad.Tests[0].Settings.PassRate = &nan

	handles, err := store.Create([]savedsuite.Header{good, bad})
	if err == nil {
		for _, h := range handles {
			_ = h.Close()
		}
		t.Skip("the storage format can save every header value; no failure to provoke")
	}

	list, listErr := store.List()
	if listErr != nil || len(list) != 0 {
		t.Errorf("after failed Create: List = %+v, %v; want empty", list, listErr)
	}
}

func TestSaveRejectsRepetitionsThatAreSavedOrNotPlanned(t *testing.T) {
	cases := map[string]domain.RepetitionResult{
		"already saved":     newTestRepetition("alpha", 1),
		"unknown test":      newTestRepetition("gamma", 1),
		"number zero":       newTestRepetition("alpha", 0),
		"number above plan": newTestRepetition("alpha", 3),
	}
	for name, rep := range cases {
		t.Run(name, func(t *testing.T) {
			store, _ := newTestStore(t)
			handle, id := newTestSuite(t, store, newTestHeader(newTestPlan("alpha", 2)))
			original := newTestRepetition("alpha", 1)
			saveRepetitions(t, handle, original)
			rep.FinishedAt = baseTime.Add(time.Hour)

			err := handle.SaveRepetition(rep)

			if err == nil {
				t.Error("SaveRepetition succeeded, want an error")
			}
			got := loadSuite(t, store, id).Repetitions
			if want := []domain.RepetitionResult{original}; !reflect.DeepEqual(got, want) {
				t.Errorf("saved data changed: %+v", got)
			}
		})
	}
}

// reportAttempt is one attempt as the runner would hand it over.
func reportAttempt(testID string, number int, runID, harnessVersion string, verdict domain.Verdict) domain.TestResult {
	return domain.TestResult{
		Key:                   domain.RunKey{RunID: runID, TestName: testID, RunNumber: number},
		Verdict:               verdict,
		Duration:              90 * time.Second,
		Cost:                  domain.CostReport{TotalUSD: 0.125, Attribution: domain.AttributionPartial, UnpricedModels: []string{"model-x"}, UnknownRunResidual: 1},
		SubjectVersion:        "1.2.0",
		SubjectModel:          "model-a",
		ObservedSubjectModels: []string{"model-a"},
		ModelValidity:         domain.ModelVerified,
		HarnessID:             "harness-a",
		HarnessVersion:        harnessVersion,
		TerminationReason:     string(domain.DispositionCompleted),
		Version:               2,
		NumericID:             7,
	}
}

func reportRepetitions() []domain.RepetitionResult {
	excluded := reportAttempt("alpha", 1, "run-1a", "2.0.1", domain.VerdictFail)
	excluded.Reasons = []domain.FailureReason{domain.ReasonStateIntegrity}

	failed := reportAttempt("alpha", 2, "run-2", "2.0.2", domain.VerdictFail)
	failed.Reasons = []domain.FailureReason{domain.ReasonAssertion}
	failed.Assertions = []domain.AssertionResult{{Class: domain.ClassArtifactCreated, Target: "out.md", Outcome: domain.AssertionFail, Expected: "created", Actual: "missing", Detail: "not found"}}
	failed.Conditions = []domain.RunCondition{{Kind: domain.ConditionExtractionDegraded, Detail: "recovered"}}
	failed.SubjectResult = domain.SubjectResult{ExitCode: 2, Stderr: "boom", RawOutput: "raw", Disposition: domain.DispositionCompleted}

	noModel := reportAttempt("beta", 1, "run-3", "2.0.2", domain.VerdictPass)
	noModel.ObservedSubjectModels = nil
	noModel.ModelValidity = domain.ModelNoEvidence
	noModel.ModelValidityDetail = "no usage"
	noModel.ModelNoEvidenceReason = domain.NoEvidenceNoData
	noModel.NegativeApplied = true
	noModel.RetainedSandboxPath = "/kept/sandbox"

	return []domain.RepetitionResult{
		{TestID: "alpha", Number: 1, FinishedAt: baseTime, Attempts: []domain.TestResult{excluded, reportAttempt("alpha", 1, "run-1b", "2.0.1", domain.VerdictPass)}},
		{TestID: "alpha", Number: 2, FinishedAt: baseTime, Attempts: []domain.TestResult{failed}},
		{TestID: "beta", Number: 1, FinishedAt: baseTime, Attempts: []domain.TestResult{noModel}},
	}
}

// buildReport assembles a report from repetitions the way a suite run does.
func buildReport(plans []savedsuite.TestPlan, reps []domain.RepetitionResult) report.Result {
	tests := make([]report.TestReport, len(plans))
	for i, plan := range plans {
		var attempts []domain.TestResult
		var runs []report.RunReport
		for _, r := range reps {
			if r.TestID != plan.ID {
				continue
			}
			attempts = append(attempts, r.Attempts...)
			last := r.Attempts[len(r.Attempts)-1]
			runs = append(runs, report.RunReport{
				Key: last.Key, Verdict: last.Verdict, Reasons: last.Reasons, Assertions: last.Assertions,
				Conditions: last.Conditions, Duration: last.Duration, Cost: last.Cost,
				NegativeApplied: last.NegativeApplied, RetainedSandboxPath: last.RetainedSandboxPath,
				SubjectVersion: last.SubjectVersion, SubjectModel: last.SubjectModel,
				HarnessID: last.HarnessID, HarnessVersion: last.HarnessVersion,
				TerminationReason: last.TerminationReason, TestVersion: last.Version, NumericID: last.NumericID,
				ObservedSubjectModels: last.ObservedSubjectModels, ModelValidity: last.ModelValidity,
				ModelValidityDetail: last.ModelValidityDetail, ModelNoEvidenceReason: last.ModelNoEvidenceReason,
				Subject: report.SubjectFailure{ExitCode: last.SubjectResult.ExitCode, Stderr: last.SubjectResult.Stderr, RawOutput: last.SubjectResult.RawOutput},
			})
		}
		agg := evaluate.Aggregate(attempts, domain.RepetitionPolicy{Repetitions: plan.Repetitions, PassRate: *plan.Settings.PassRate})
		tests[i] = report.TestReport{TestName: plan.ID, NumericID: agg.NumericID, Description: plan.Description, Layer: plan.Layer, Aggregate: agg, Runs: runs}
	}
	return report.Build("example-suite", baseTime, baseTime.Add(time.Hour), tests, "/catalog")
}

func TestReportFromLoadedResultsEqualsReportFromOriginals(t *testing.T) {
	store, _ := newTestStore(t)
	plans := []savedsuite.TestPlan{newTestPlan("alpha", 2), newTestPlan("beta", 1)}
	handle, id := newTestSuite(t, store, newTestHeader(plans...))
	reps := reportRepetitions()

	// Saved in completion order, which differs from plan order.
	saveRepetitions(t, handle, reps[2], reps[1], reps[0])
	closeHandle(t, handle)
	loaded := loadSuite(t, store, id)

	if got, want := repetitionNames(loaded.Repetitions), []string{"alpha#1", "alpha#2", "beta#1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded order = %v, want %v", got, want)
	}
	got, want := buildReport(loaded.Header.Tests, loaded.Repetitions), buildReport(plans, reps)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("report differs\n got: %+v\nwant: %+v", got, want)
	}
}
