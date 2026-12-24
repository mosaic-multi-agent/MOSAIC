package e2e

// Shared by the parallel scenarios: building the scripted dispatches, running
// an authored suite and reading the parts of the report they assert on.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
)

// artifactRoot is the prefix of the run's artifacts, as a script writes it.
const artifactRoot = "Orchestration-{run_id}/"

// plannedDispatch is one dispatch of a parallel scenario's script.
type plannedDispatch struct {
	agent, label, instanceID, task string
	inputs, outputs                []string // below artifactRoot
}

func (p plannedDispatch) turn(inBackground bool) fake.SubjectTurn {
	below := func(paths []string) []string {
		var out []string
		for _, path := range paths {
			out = append(out, artifactRoot+path)
		}
		return out
	}
	return fake.SubjectTurn{
		Invoke: scriptedAgent(p.agent), Label: p.label, Background: inBackground,
		Message: &domain.TaskMessage{
			AgentInstanceID: p.instanceID,
			TaskDescription: p.task,
			InputArtifacts:  below(p.inputs),
			OutputArtifacts: below(p.outputs),
		},
	}
}

// scenarioRun is what one run of an authored suite produced.
type scenarioRun struct {
	Outcome
	trace []traceEntry
	doc   parallelReport
}

type parallelReport struct {
	Tests []struct {
		Aggregate struct {
			Verdict               string             `json:"verdict"`
			Counted               int                `json:"counted"`
			Passed                int                `json:"passed"`
			InfrastructureFailure bool               `json:"infrastructure_failure"`
			Exclusions            []wireExclusionDoc `json:"exclusions"`
		} `json:"aggregate"`
		Runs []parallelRunReport `json:"runs"`
	} `json:"tests"`
}

type parallelRunReport struct {
	Run               wireRunKeyDoc      `json:"run"`
	Verdict           string             `json:"verdict"`
	Reasons           []string           `json:"reasons"`
	Assertions        []parallelResult   `json:"assertions"`
	Conditions        []wireConditionDoc `json:"conditions"`
	TerminationReason string             `json:"termination_reason"`
}

type parallelResult struct {
	Class   string `json:"class"`
	Target  string `json:"target"`
	Outcome string `json:"outcome"`
	Actual  string `json:"actual"`
	Detail  string `json:"detail"`
}

// runParallel runs one authored suite with the scripted subject on the direct
// delivery path. format "text" yields the text report; the structured report
// is then not decoded.
func runParallel(t *testing.T, dir, suiteFile, format string, plugin fake.PluginMode, turns []fake.SubjectTurn) scenarioRun {
	t.Helper()
	tracePath := filepath.Join(t.TempDir(), "trace.json")
	t.Setenv(traceEnvVar, tracePath)

	sc := Scenario{
		Dir:       dir,
		SuitePath: suiteFile,
		Script: fake.Options{
			SubjectTurns: turns,
			Plugin:       plugin,
		},
	}
	if format == "text" {
		sc.Args = []string{"run", filepath.Join(moduleRoot(t), filepath.FromSlash(dir), suiteFile),
			"--format", "text", "--subject-model", scenarioSubjectModel}
	}

	run := scenarioRun{Outcome: RunScenario(t, sc)}
	if data, err := os.ReadFile(tracePath); err == nil {
		if err := json.Unmarshal(data, &run.trace); err != nil {
			t.Fatalf("decoding the trace: %v", err)
		}
	}
	if format != "text" {
		if err := json.Unmarshal(run.Stdout, &run.doc); err != nil {
			t.Fatalf("decoding the report: %v\nstdout:\n%s\nstderr:\n%s", err, run.Stdout, run.Stderr)
		}
	}
	return run
}

// onlyRun returns the single run of the single test.
func (r scenarioRun) onlyRun(t *testing.T) parallelRunReport {
	t.Helper()
	if len(r.doc.Tests) != 1 || len(r.doc.Tests[0].Runs) != 1 {
		t.Fatalf("want one test with one run:\n%s\nstderr:\n%s", r.Stdout, r.Stderr)
	}
	return r.doc.Tests[0].Runs[0]
}

// runPath is the path of an artifact of the given run, as the subject saw it.
func runPath(run parallelRunReport, path string) string {
	return "Orchestration-" + run.Run.RunID + "/" + path
}

// deliveries returns the delivered dispatches by label, and the labels in the
// order their replies arrived.
func (r scenarioRun) deliveries() (map[string]traceEntry, string) {
	byLabel := map[string]traceEntry{}
	var order []string
	for _, e := range r.trace {
		if e.Kind == string(domain.OutcomeDeliver) {
			byLabel[e.Label] = e
			order = append(order, e.Label)
		}
	}
	return byLabel, strings.Join(order, ",")
}

// requireOwnReply checks that a dispatch got the reply meant for it, carrying
// the identifier it was sent with.
func requireOwnReply(t *testing.T, e traceEntry, instanceID, statusMessage string) {
	t.Helper()
	var reply struct {
		AgentInstanceID string `json:"agent_instance_id"`
		StatusMessage   string `json:"status_message"`
	}
	if err := json.Unmarshal([]byte(e.Reply), &reply); err != nil {
		t.Errorf("dispatch %q: reply is not JSON: %v (%q)", e.Label, err, e.Reply)
		return
	}
	if reply.AgentInstanceID != instanceID || reply.StatusMessage != statusMessage {
		t.Errorf("dispatch %q: reply = %q, want %q addressed to %q", e.Label, e.Reply, statusMessage, instanceID)
	}
}

// failedResults lists the assertion results that did not pass.
func failedResults(run parallelRunReport) []parallelResult {
	var out []parallelResult
	for _, a := range run.Assertions {
		if a.Outcome != "pass" {
			out = append(out, a)
		}
	}
	return out
}

// findFailure reports whether a failed result of class mentions every one of
// the given texts in its target or detail.
func findFailure(failed []parallelResult, class string, texts ...string) bool {
next:
	for _, a := range failed {
		if a.Class != class {
			continue
		}
		for _, text := range texts {
			if !strings.Contains(a.Target+" "+a.Detail, text) {
				continue next
			}
		}
		return true
	}
	return false
}
