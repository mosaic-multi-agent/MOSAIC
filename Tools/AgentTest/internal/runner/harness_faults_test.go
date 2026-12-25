package runner_test

// Faults only the harness plugin can see: it leaves one file per fault in the
// harness-faults/ folder of the control directory, and a run with such a file
// is a failure of the tool, never a mistake of the subject.
//
// The folder name and file form are written literally here: they are what the
// plugins, which are not Go code, put on disk.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/evaluate"
	"mosaic-agent-test/internal/invlog"
	"mosaic-agent-test/internal/runner"
	"mosaic-agent-test/internal/runstate"
)

const faultsFolder = "harness-faults"

// faultAdapters are the two kinds of harness adapter: fault files count for
// both.
var faultAdapters = map[string]func(*harness) domain.HarnessAdapter{
	"without plugin status": func(h *harness) domain.HarnessAdapter { return h.Adapter },
	"with plugin status": func(h *harness) domain.HarnessAdapter {
		return &reportingAdapter{stubAdapter: h.Adapter, status: fixedStatus(domain.PluginActive, "")}
	},
}

type faultRun struct {
	// files are written into the fault folder while the subject runs.
	files map[string]string
	// prepare further arranges the control directory while the subject runs.
	prepare func(h *harness, sb domain.Sandbox) error
	// ending ends the subject after the control directory is arranged. nil
	// means it completes by itself.
	ending func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error)
	// request adjusts the request before the run.
	request func(*runner.Request)
}

func endingWith(result domain.SubjectResult) func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) {
	return func(context.Context, domain.SpawnPlan) (domain.SubjectResult, error) { return result, nil }
}

func writeFaultFiles(sb domain.Sandbox, files map[string]string) error {
	dir := filepath.Join(sb.ControlDir, faultsFolder)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func faultFile(token, cause string) string {
	data, _ := json.Marshal(map[string]string{"token": token, "cause": cause})
	return string(data)
}

// runWithFaults runs one whole attempt, returning the result and the evidence
// the evaluator saw.
func runWithFaults(t *testing.T, adapter string, run faultRun) (domain.TestResult, domain.RunEvidence) {
	t.Helper()
	h := newHarness(t)
	h.Deps.Adapter = faultAdapters[adapter](h)
	h.Deps.ObservedModels = selectedModelObserved{}
	h.Launcher.launchFn = func(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
		sb := h.Adapter.lastProvisionReq.Sandbox
		if run.files != nil {
			if err := writeFaultFiles(sb, run.files); err != nil {
				return domain.SubjectResult{}, err
			}
		}
		if run.prepare != nil {
			if err := run.prepare(h, sb); err != nil {
				return domain.SubjectResult{}, err
			}
		}
		if run.ending != nil {
			return run.ending(ctx, plan)
		}
		return completed, nil
	}
	req := newRequest("faults")
	if run.request != nil {
		run.request(&req)
	}

	var evidence domain.RunEvidence
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := runner.Run(ctx, h.Deps, req, func(ev domain.RunEvidence) domain.TestResult {
		evidence = ev
		return evaluate.Evaluate(ev)
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return result, evidence
}

func faultConditionsOf(result domain.TestResult) string {
	var causes []string
	for _, c := range result.Conditions {
		if c.Kind == domain.ConditionInfrastructureFault {
			causes = append(causes, c.Detail)
		}
	}
	return strings.Join(causes, "\n")
}

// assertFailedByTheTool checks that the run is an infrastructure failure that
// names each of wantCauses.
func assertFailedByTheTool(t *testing.T, result domain.TestResult, wantCauses ...string) {
	t.Helper()
	if result.Verdict != domain.VerdictFail {
		t.Errorf("verdict = %q, want %q", result.Verdict, domain.VerdictFail)
	}
	if !slices.Contains(result.Reasons, domain.ReasonInfrastructure) ||
		slices.Contains(result.Reasons, domain.ReasonAssertion) ||
		slices.Contains(result.Reasons, domain.ReasonTimeout) {
		t.Errorf("reasons = %v, want INFRASTRUCTURE without ASSERTION or TIMEOUT", result.Reasons)
	}
	conditions := faultConditionsOf(result)
	for _, want := range wantCauses {
		if !strings.Contains(conditions, want) {
			t.Errorf("fault conditions = %q, want one naming %q", conditions, want)
		}
	}
}

// stopEarly is a subject stopped by the early-exit sentinel.
func stopEarly(ctx context.Context, plan domain.SpawnPlan) (domain.SubjectResult, error) {
	if err := os.WriteFile(plan.EarlyExitSentinel, nil, 0o644); err != nil {
		return domain.SubjectResult{}, err
	}
	<-ctx.Done()
	return domain.SubjectResult{Disposition: domain.DispositionTimedOut}, nil
}

// runOutOfTime is a subject that only ends at the declared timeout.
func runOutOfTime(ctx context.Context, _ domain.SpawnPlan) (domain.SubjectResult, error) {
	<-ctx.Done()
	return domain.SubjectResult{Disposition: domain.DispositionTimedOut}, nil
}

func withShortTimeout(req *runner.Request) {
	limit := 300 * time.Millisecond
	req.Settings.Timeout = &limit
}

func TestRun_FaultFile_IsAnInfrastructureFailureHoweverTheRunEnded(t *testing.T) {
	const cause = "reply program exceeded its time limit"
	stopped := domain.DispositionInfrastructureStop
	endings := map[string]struct {
		run             faultRun
		wantDisposition domain.RunDisposition
		wantExclusion   domain.ExclusionReason
	}{
		"normal end": {faultRun{}, stopped, domain.ExclusionInfrastructure},
		"non-zero exit": {faultRun{ending: endingWith(domain.SubjectResult{
			Disposition: domain.DispositionCompleted, ExitCode: 1})}, stopped, domain.ExclusionInfrastructure},
		"early stop": {faultRun{ending: stopEarly}, stopped, domain.ExclusionInfrastructure},
		"turn limit": {faultRun{ending: endingWith(domain.SubjectResult{
			Disposition: domain.DispositionTurnLimit})}, stopped, domain.ExclusionInfrastructure},
		"timeout": {faultRun{ending: runOutOfTime, request: withShortTimeout}, stopped, domain.ExclusionInfrastructure},
		// A subject that never started stays a spawn failure; the fault's
		// cause is still reported.
		"failed to start": {faultRun{ending: endingWith(domain.SubjectResult{
			Disposition: domain.DispositionSpawnFailed})}, domain.DispositionSpawnFailed, domain.ExclusionSpawnFailed},
	}
	for adapter := range faultAdapters {
		for name, tc := range endings {
			t.Run(adapter+"/"+name, func(t *testing.T) {
				run := tc.run
				run.files = map[string]string{"one.json": faultFile("tok-1", cause)}

				result, _ := runWithFaults(t, adapter, run)

				assertFailedByTheTool(t, result, cause)
				if got := result.SubjectResult.Disposition; got != tc.wantDisposition {
					t.Errorf("disposition = %q, want %q", got, tc.wantDisposition)
				}
				if got := evaluate.ExclusionOf(result); got != tc.wantExclusion {
					t.Errorf("exclusion = %q, want %q", got, tc.wantExclusion)
				}
			})
		}
	}
}

func assertExcludedAsInfrastructure(t *testing.T, result domain.TestResult) {
	t.Helper()
	if got := evaluate.ExclusionOf(result); got != domain.ExclusionInfrastructure {
		t.Errorf("exclusion = %q, want %q", got, domain.ExclusionInfrastructure)
	}
}

func TestRun_SeveralFaultFiles_NamesEveryCause(t *testing.T) {
	for adapter := range faultAdapters {
		t.Run(adapter, func(t *testing.T) {
			result, ev := runWithFaults(t, adapter, faultRun{files: map[string]string{
				"first.json":  faultFile("tok-1", "reply program is missing"),
				"second.json": faultFile("tok-2", "reply program crashed"),
			}})

			assertFailedByTheTool(t, result, "reply program is missing", "reply program crashed")
			assertExcludedAsInfrastructure(t, result)
			if causes := faultCausesOf(ev); len(causes) != 2 {
				t.Errorf("fault records = %v, want one per file", causes)
			}
		})
	}
}

func TestRun_UnreadableFaultFile_IsItselfAFault(t *testing.T) {
	cases := map[string]string{
		"empty":            "",
		"not JSON":         "half a fau",
		"not an object":    `["cause"]`,
		"null":             "null",
		"without a cause":  `{"token": "tok-1"}`,
		"with empty cause": `{"token": "tok-1", "cause": ""}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			result, _ := runWithFaults(t, "without plugin status", faultRun{
				files: map[string]string{"broken-fault.json": content},
			})

			assertFailedByTheTool(t, result, "broken-fault.json")
			assertExcludedAsInfrastructure(t, result)
		})
	}
}

// A directory where a fault file is expected cannot be read on any platform.
func TestRun_FaultEntryThatCannotBeRead_IsItselfAFault(t *testing.T) {
	for adapter := range faultAdapters {
		t.Run(adapter, func(t *testing.T) {
			result, _ := runWithFaults(t, adapter, faultRun{
				files: map[string]string{"good.json": faultFile("tok-1", "reply program crashed")},
				prepare: func(_ *harness, sb domain.Sandbox) error {
					return os.Mkdir(filepath.Join(sb.ControlDir, faultsFolder, "locked-fault.json"), 0o755)
				},
			})

			assertFailedByTheTool(t, result, "locked-fault.json", "reply program crashed")
			assertExcludedAsInfrastructure(t, result)
		})
	}
}

func TestRun_FaultFolderThatCannotBeListed_IsAFault(t *testing.T) {
	result, _ := runWithFaults(t, "without plugin status", faultRun{
		prepare: func(_ *harness, sb domain.Sandbox) error {
			return os.WriteFile(filepath.Join(sb.ControlDir, faultsFolder), []byte("not a folder"), 0o644)
		},
	})

	assertFailedByTheTool(t, result, faultsFolder)
	assertExcludedAsInfrastructure(t, result)
}

func faultRecordsOf(ev domain.RunEvidence) []domain.LogRecord {
	var records []domain.LogRecord
	for _, r := range ev.Records {
		if r.Kind == domain.RecordRun && r.Event == domain.RunEventInfrastructureFault {
			records = append(records, r)
		}
	}
	return records
}

func TestRun_FaultRecord_NamesTheDispatchWhereKnown(t *testing.T) {
	cases := map[string]struct {
		content   string
		wantToken string
		wantSeq   int
	}{
		"tracked dispatch": {faultFile("tok-7", "crashed"), "tok-7", 7},
		"unknown dispatch": {faultFile("tok-99", "crashed"), "tok-99", 0},
		"empty token":      {faultFile("", "crashed"), "", 0},
		"absent token":     {`{"cause": "crashed"}`, "", 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tracked := trackedAgent(7, "writer", domain.DispatchDelivered, "a.md")
			tracked.CorrelationToken = "tok-7"

			_, ev := runWithFaults(t, "without plugin status", faultRun{
				files: map[string]string{"one.json": tc.content},
				prepare: func(h *harness, sb domain.Sandbox) error {
					return trackInRunState(h, sb, tracked)
				},
			})

			records := faultRecordsOf(ev)
			if len(records) != 1 {
				t.Fatalf("fault records = %+v, want one", records)
			}
			r := records[0]
			if r.Detail != "crashed" || r.CorrelationToken != tc.wantToken || r.Seq != tc.wantSeq {
				t.Errorf("record detail, token, seq = %q, %q, %d, want %q, %q, %d",
					r.Detail, r.CorrelationToken, r.Seq, "crashed", tc.wantToken, tc.wantSeq)
			}
			if r.TestID != "faults" || r.RunNumber != 1 {
				t.Errorf("record test, run = %q, %d, want %q, 1", r.TestID, r.RunNumber, "faults")
			}
		})
	}
}

// The reply program may have recorded the same failure itself.
func TestRun_FaultAlsoRecordedByTheReplyProgram_IsOneInfrastructureFailure(t *testing.T) {
	result, _ := runWithFaults(t, "without plugin status", faultRun{
		files: map[string]string{"one.json": faultFile("tok-1", "the plugin saw the program fail")},
		prepare: func(_ *harness, sb domain.Sandbox) error {
			return invlog.NewLog(sb.InvocationLogPath()).Append(domain.LogRecord{
				Kind:      domain.RecordRun,
				Event:     domain.RunEventInfrastructureFault,
				TestID:    "faults",
				RunNumber: 1,
				Detail:    "the program could not update run state",
			})
		},
	})

	assertFailedByTheTool(t, result,
		"the plugin saw the program fail", "the program could not update run state")
	assertExcludedAsInfrastructure(t, result)
}

// The assertion fails, which a negative test would invert into a pass.
func TestRun_FaultFile_DoesNotLetANegativeTestPass(t *testing.T) {
	for adapter := range faultAdapters {
		t.Run(adapter, func(t *testing.T) {
			result, _ := runWithFaults(t, adapter, faultRun{
				files: map[string]string{"one.json": faultFile("tok-1", "reply program crashed")},
				request: func(req *runner.Request) {
					req.Test.Definition.Negative = true
					req.Test.Definition.Assertions.ArtifactCreated = []string{"never-written.md"}
				},
			})

			assertFailedByTheTool(t, result, "reply program crashed")
			assertExcludedAsInfrastructure(t, result)
		})
	}
}

func TestRun_WithoutFaultFiles_IsLeftAlone(t *testing.T) {
	folders := map[string]faultRun{
		"no folder":    {},
		"empty folder": {files: map[string]string{}},
	}
	for adapter := range faultAdapters {
		for name, run := range folders {
			t.Run(adapter+"/"+name, func(t *testing.T) {
				result, ev := runWithFaults(t, adapter, run)

				assertLeftAlone(t, result, ev)
				if slices.Contains(result.Reasons, domain.ReasonInfrastructure) {
					t.Errorf("reasons = %v, want no INFRASTRUCTURE", result.Reasons)
				}
			})
		}
	}
}

// trackInRunState adds the dispatches to the run state of sb.
func trackInRunState(h *harness, sb domain.Sandbox, dispatches ...domain.TrackedDispatch) error {
	_, err := runstate.NewStore(sb.ControlDir, h.Clock).Update(func(s domain.RunState) (domain.RunState, error) {
		return s.Apply(domain.StateDelta{TrackDispatches: dispatches}), nil
	})
	return err
}
