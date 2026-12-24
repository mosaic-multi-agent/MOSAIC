package opencodev2_test

// Failures of the interceptor program, including a refused release. None of them
// lets the native tool run (checked for every run), each leaves a harness fault
// file, and the subject sees only the neutral refusal text. A refusal of the
// dispatch itself is an ordinary answer and leaves none.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const refusalText = "This operation could not be completed."

// harnessFaults reads the fault files the plugin left in the control directory.
func harnessFaults(t *testing.T, out pluginOutcome) []obj {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(out.ControlDir, "harness-faults", "*.json"))
	if err != nil {
		t.Fatalf("listing harness faults: %v", err)
	}
	var faults []obj
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		var fault obj
		if err := json.Unmarshal(data, &fault); err != nil {
			t.Fatalf("fault file %s is not a JSON object: %v", p, err)
		}
		faults = append(faults, fault)
	}
	return faults
}

func assertNoHarnessFault(t *testing.T, out pluginOutcome) {
	t.Helper()
	if faults := harnessFaults(t, out); len(faults) != 0 {
		t.Errorf("harness faults = %v, want none", faults)
	}
}

// assertHarnessFault requires every fault file to name the dispatch and a cause,
// and at least one to exist.
func assertHarnessFault(t *testing.T, out pluginOutcome, id string) {
	t.Helper()
	faults := harnessFaults(t, out)
	if len(faults) == 0 {
		t.Errorf("no harness fault file was written")
	}
	for _, f := range faults {
		if cause, _ := f["cause"].(string); f["token"] != id || cause == "" {
			t.Errorf("fault = %v, want token %q and a cause", f, id)
		}
	}
}

type failureCase struct {
	files   func(phase string) map[string]string
	program string
}

func failureCases(t *testing.T) map[string]failureCase {
	t.Helper()
	output := func(text string) failureCase {
		return failureCase{files: func(phase string) map[string]string {
			return map[string]string{"reply-" + phase: text}
		}}
	}
	return map[string]failureCase{
		"missing program":  {program: filepath.Join(t.TempDir(), "no-such-program")},
		"no output":        output(""),
		"non-JSON output":  output("not json at all"),
		"JSON array":       output("[1,2]"),
		"empty decision":   output(`{}`),
		"unknown decision": output(`{"decision":"maybe"}`),
		// The body is a valid answer for the phase, so only the exit code
		// makes it a failure.
		"non-zero exit": {files: func(phase string) map[string]string {
			valid := acceptReply
			if phase == "release" {
				valid = deliverAnswer("answer from a failed program")
			}
			return map[string]string{"reply-" + phase: valid, "exit-" + phase: "2"}
		}},
		"time limit": {files: func(phase string) map[string]string {
			return map[string]string{"hang-" + phase: ""}
		}},
	}
}

func failingRun(c failureCase, phase string, steps ...pluginStep) pluginRun {
	run := accepting(steps...)
	run.Program = c.program
	run.Scenario.ClampMS = 4000
	if c.files != nil {
		for name, content := range c.files(phase) {
			run.Files[name] = content
		}
	}
	return run
}

func TestPluginRuns_FailureBeforeTheFirstAnswerIsAToolError(t *testing.T) {
	t.Parallel()
	for name, c := range failureCases(t) {
		c := c
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := runPlugin(t, failingRun(c, "pre",
				dispatch("a", "call_1", taskInput("worker", "d")),
				idle("i", "ses_p"), waitIdle("i", 3000),
			))

			assertFailed(t, out, "a", refusalText)
			assertHarnessFault(t, out, "call_1")
			if len(out.Deliveries) != 0 {
				t.Errorf("a reply was delivered: %v", out.Deliveries)
			}
			if !out.Steps[2].Resolved {
				t.Errorf("a failed dispatch holds the session")
			}
		})
	}
}

func TestPluginRuns_FailureAfterTheFirstAnswerDeliversTheRefusalText(t *testing.T) {
	t.Parallel()
	for name, c := range failureCases(t) {
		c := c
		if c.program != "" {
			continue // a missing program already fails the first answer
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out := runPlugin(t, failingRun(c, "release",
				dispatch("a", "call_1", taskInput("worker", "d")),
				awaitDeliveries(1),
				pause(800),
				idle("i", "ses_p"), waitIdle("i", 3000),
			))

			session := startedSession(t, out, "a")
			if len(out.Deliveries) != 1 {
				t.Fatalf("deliveries = %d, want exactly 1", len(out.Deliveries))
			}
			assertDelivery(t, out.Deliveries[0], session, "worker", "d", refusalText)
			assertHarnessFault(t, out, "call_1")
			if !out.Steps[4].Resolved {
				t.Errorf("a failed dispatch still holds the session")
			}
		})
	}
}

func TestPluginRuns_DeniedDispatchFailsWithTheReason(t *testing.T) {
	t.Parallel()
	run := accepting(dispatch("a", "call_1", taskInput("worker", "d")), idle("i", "ses_p"), waitIdle("i", 3000))
	run.Files["reply-pre"] = `{"decision":"deny","reason":"blocked by policy"}`
	out := runPlugin(t, run)

	assertFailed(t, out, "a", "blocked by policy")
	assertNoHarnessFault(t, out)
	if len(out.Deliveries) != 0 || !out.Steps[2].Resolved {
		t.Errorf("a denied dispatch delivered %v, hold ended = %v", out.Deliveries, out.Steps[2].Resolved)
	}
}

func TestPluginRuns_RefusedReleaseIsAFaultAndDeliversTheRefusalText(t *testing.T) {
	t.Parallel()
	run := accepting(
		dispatch("a", "call_1", taskInput("worker", "d")),
		awaitDeliveries(1),
		pause(800),
		idle("i", "ses_p"), waitIdle("i", 3000),
	)
	run.Files["reply-release"] = `{"decision":"deny","reason":"two stubs fit equally well"}`
	out := runPlugin(t, run)

	session := startedSession(t, out, "a")
	if len(out.Deliveries) != 1 {
		t.Fatalf("deliveries = %d, want exactly 1", len(out.Deliveries))
	}
	assertDelivery(t, out.Deliveries[0], session, "worker", "d", refusalText)
	assertHarnessFault(t, out, "call_1")
	if !out.Steps[4].Resolved {
		t.Errorf("a refused release still holds the session")
	}
}
