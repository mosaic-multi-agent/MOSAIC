package preflight_test

// Preflight checks of release conditions that name several dispatches.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/stubmatch"
)

// awaitOne is one selector as written in a list.
func awaitOne(agent, artifact string) string {
	return `{"tool":"Task","agent":"` + agent + `","output_artifact":"` + artifact + `"}`
}

func onAll(event string, selectors ...string) string {
	return `{"` + event + `":[` + strings.Join(selectors, ",") + `]}`
}

// answeredStub answers the agent's call for the artifact; release may be "".
func answeredStub(agent, artifact, release string) string {
	return releaseStub(agent, "1", makes(artifact), release)
}

func diagnosticsOf(report authoring.Report, code string) []authoring.Diagnostic {
	var out []authoring.Diagnostic
	for _, d := range report.Diagnostics {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

// onlyDiagnostic fails unless the code is reported exactly once, as an error.
func onlyDiagnostic(t *testing.T, report authoring.Report, code string) authoring.Diagnostic {
	t.Helper()
	found := diagnosticsOf(report, code)
	if len(found) != 1 || found[0].Severity != authoring.SeverityError {
		t.Fatalf("%s diagnostics = %+v, want one error; all: %v", code, found, report.Diagnostics)
	}
	return found[0]
}

func TestValidate_OneUnanswerableDispatchAmongSeveral_IsReportedByPosition(t *testing.T) {
	_, report := validateRelease(t, "halt",
		releaseStub("researcher", "1", "", onAll("started",
			awaitOne("writer", "a.md"), awaitOne("editor", "c.md"), awaitOne("writer", "b.md"))),
		answeredStub("writer", "a.md", ""),
		answeredStub("writer", "b.md", ""),
		releaseStub("editor", "2", makes("c.md"), ""),
	)

	found := onlyDiagnostic(t, report, unanswerableCode)
	if found.Pointer != "stubs[0].release_when.started[1]" {
		t.Errorf("pointer = %q, want the second entry", found.Pointer)
	}
	if !strings.Contains(found.Message, "editor") {
		t.Errorf("message %q does not say which dispatch", found.Message)
	}
}

func TestValidate_EveryUnanswerableDispatchIsReported(t *testing.T) {
	_, report := validateRelease(t, "halt",
		releaseStub("researcher", "1", "", onAll("finished",
			awaitOne("writer", "a.md"), awaitOne("editor", "b.md"))),
	)

	found := diagnosticsOf(report, unanswerableCode)
	if len(found) != 2 || found[0].Pointer != "stubs[0].release_when.finished[0]" ||
		found[1].Pointer != "stubs[0].release_when.finished[1]" {
		t.Errorf("diagnostics = %+v, want one per entry", found)
	}
}

func TestValidate_UndeclaredAgentAmongSeveral_IsReportedByPosition(t *testing.T) {
	_, report := validateRelease(t, "halt",
		releaseStub("researcher", "1", "", onAll("started",
			awaitOne("writer", "a.md"), awaitOne("ghost", "b.md"))),
		answeredStub("writer", "a.md", ""),
	)

	found := onlyDiagnostic(t, report, "unknown-collaborator")
	if found.Pointer != "stubs[0].release_when.started[1]" {
		t.Errorf("pointer = %q, want the second entry", found.Pointer)
	}
}

func TestValidate_ListOfOne_KeepsThePointerOfTheSingleForm(t *testing.T) {
	_, report := validateRelease(t, "halt",
		releaseStub("researcher", "1", "", onAll("started", awaitOne("writer", "a.md"))),
	)

	found := onlyDiagnostic(t, report, unanswerableCode)
	if found.Pointer != "stubs[0].release_when" {
		t.Errorf("pointer = %q, want stubs[0].release_when", found.Pointer)
	}
}

// assertNamesStubs fails unless the message names exactly the stubs at the
// given indexes of the registry.
func assertNamesStubs(t *testing.T, plan preflight.Plan, message string, named ...int) {
	t.Helper()
	want := map[int]bool{}
	for _, i := range named {
		want[i] = true
	}
	for i, stub := range plan.Tests[0].Registry.Stubs {
		label := stubmatch.Label(stub)
		if got := strings.Contains(message, label); got != want[i] {
			t.Errorf("message %q names %q = %v, want %v", message, label, got, want[i])
		}
	}
}

// The writer has a single stub, so the wait on it is certain.
func TestValidate_CircleThroughAnyAwaitedDispatch_IsRejected(t *testing.T) {
	for position := range 3 {
		t.Run(fmt.Sprintf("entry %d", position), func(t *testing.T) {
			free := []string{awaitOne("editor", "free.md"), awaitOne("editor", "other.md")}
			back := awaitOne("writer", "back.md")
			entries := append(append(append([]string{}, free[:position]...), back), free[position:]...)

			plan, report := validateRelease(t, "halt",
				answeredStub("researcher", "a.md", onAll("finished", entries...)),
				answeredStub("writer", "back.md", on("finished", "researcher", "a.md")),
				answeredStub("editor", "free.md", ""),
				answeredStub("editor", "other.md", ""),
			)

			found := onlyDiagnostic(t, report, circularCode)
			assertNamesStubs(t, plan, found.Message, 0, 1)
		})
	}
}

func TestValidate_TwoCirclesSharingAStub_AreBothReported(t *testing.T) {
	plan, report := validateRelease(t, "halt",
		answeredStub("researcher", "a.md", onAll("finished",
			awaitOne("writer", "b.md"), awaitOne("editor", "c.md"))),
		answeredStub("writer", "b.md", on("finished", "researcher", "a.md")),
		answeredStub("editor", "c.md", on("finished", "researcher", "a.md")),
	)

	found := diagnosticsOf(report, circularCode)
	if len(found) != 2 {
		t.Fatalf("circle diagnostics = %+v, want two; all: %v", found, report.Diagnostics)
	}
	writer := stubmatch.Label(plan.Tests[0].Registry.Stubs[1])
	first, second := found[0], found[1]
	if !strings.Contains(first.Message, writer) {
		first, second = second, first
	}
	assertNamesStubs(t, plan, first.Message, 0, 1)
	assertNamesStubs(t, plan, second.Message, 0, 2)
}

// assertWaitingOrder fails unless the message lists the stubs at the given
// indexes in that cyclic order, whichever of them it starts with.
func assertWaitingOrder(t *testing.T, plan preflight.Plan, message string, order ...int) {
	t.Helper()
	at := make([]int, len(order))
	first := 0
	for i, index := range order {
		at[i] = strings.Index(message, stubmatch.Label(plan.Tests[0].Registry.Stubs[index]))
		if at[i] < at[first] {
			first = i
		}
	}
	rotated := append(append([]int{}, at[first:]...), at[:first]...)
	if !slices.IsSorted(rotated) {
		t.Errorf("message %q does not list the stubs in the waiting order %v", message, order)
	}
}

// The shorter circle runs through a stub that the longer one has already
// explored.
func TestValidate_CircleThroughAnExploredStub_IsReported(t *testing.T) {
	toWriter, toEditor := awaitOne("writer", "b.md"), awaitOne("editor", "c.md")
	for name, entries := range map[string][]string{
		"longer circle first":  {toWriter, toEditor},
		"shorter circle first": {toEditor, toWriter},
	} {
		t.Run(name, func(t *testing.T) {
			plan, report := validateRelease(t, "halt",
				answeredStub("researcher", "a.md", onAll("finished", entries...)),
				answeredStub("writer", "b.md", on("finished", "editor", "c.md")),
				answeredStub("editor", "c.md", on("finished", "researcher", "a.md")),
			)

			found := diagnosticsOf(report, circularCode)
			if len(found) != 2 {
				t.Fatalf("circle diagnostics = %+v, want two; all: %v", found, report.Diagnostics)
			}
			writer := stubmatch.Label(plan.Tests[0].Registry.Stubs[1])
			long, short := found[0], found[1]
			if !strings.Contains(long.Message, writer) {
				long, short = short, long
			}
			assertNamesStubs(t, plan, long.Message, 0, 1, 2)
			assertWaitingOrder(t, plan, long.Message, 0, 1, 2)
			assertNamesStubs(t, plan, short.Message, 0, 2)
		})
	}
}

func TestValidate_CircleThroughEqualEntries_IsReportedOnce(t *testing.T) {
	back := awaitOne("writer", "b.md")
	plan, report := validateRelease(t, "halt",
		answeredStub("researcher", "a.md", onAll("finished", back, back)),
		answeredStub("writer", "b.md", on("finished", "researcher", "a.md")),
	)

	found := onlyDiagnostic(t, report, circularCode)
	assertNamesStubs(t, plan, found.Message, 0, 1)
}

// Both writer stubs may answer the awaited dispatch, so neither is certainly
// waited for, although each of them waits for the researcher.
func TestValidate_ListEntryTwoStubsCanAnswer_IsNoCircle(t *testing.T) {
	plan, report := validateRelease(t, "halt",
		answeredStub("researcher", "a.md", onAll("finished",
			awaitOne("editor", "c.md"), awaitOne("writer", "b.md"))),
		answeredStub("writer", "b.md", on("finished", "researcher", "a.md")),
		answeredStub("writer", "other.md", on("finished", "researcher", "a.md")),
		answeredStub("editor", "c.md", ""),
	)

	assertAccepted(t, plan, report, 3)
}

func TestValidate_StubAwaitingItselfAmongSeveral_IsRejected(t *testing.T) {
	for _, event := range []string{"started", "finished"} {
		t.Run(event, func(t *testing.T) {
			plan, report := validateRelease(t, "halt",
				answeredStub("researcher", "a.md", onAll(event,
					awaitOne("writer", "b.md"), awaitOne("researcher", "a.md"))),
				answeredStub("writer", "b.md", ""),
			)

			found := onlyDiagnostic(t, report, circularCode)
			assertNamesStubs(t, plan, found.Message, 0)
		})
	}
}

func TestValidate_GenericResponse_StillReportsCirclesThroughSeveral(t *testing.T) {
	_, report := validateRelease(t, "generic-response",
		answeredStub("researcher", "a.md", onAll("finished",
			awaitOne("editor", "none.md"), awaitOne("writer", "b.md"))),
		answeredStub("writer", "b.md", on("finished", "researcher", "a.md")),
	)

	onlyDiagnostic(t, report, circularCode)
	if found := diagnosticsOf(report, unanswerableCode); len(found) != 0 {
		t.Errorf("unexpected diagnostics: %+v", found)
	}
}

func TestValidate_SeveralDispatchesThatCanBeMet_AreAccepted(t *testing.T) {
	both := []string{awaitOne("writer", "b.md"), awaitOne("editor", "c.md")}
	cases := map[string]struct {
		policy     string
		conditions int
		stubs      []string
	}{
		"each has a stub": {"halt", 1, []string{
			answeredStub("researcher", "a.md", onAll("finished", both...)),
			answeredStub("writer", "b.md", ""),
			answeredStub("editor", "c.md", ""),
		}},
		"the generic response": {"generic-response", 1, []string{
			answeredStub("researcher", "a.md", onAll("finished", both...)),
		}},
		"others wait for the one that waits for their start": {"halt", 3, []string{
			answeredStub("researcher", "a.md", onAll("started", both...)),
			answeredStub("writer", "b.md", on("finished", "researcher", "a.md")),
			answeredStub("editor", "c.md", on("finished", "researcher", "a.md")),
		}},
		"two paths to the same stub": {"halt", 2, []string{
			answeredStub("researcher", "a.md", onAll("finished", both...)),
			answeredStub("writer", "b.md", on("finished", "editor", "c.md")),
			answeredStub("editor", "c.md", ""),
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			plan, report := validateRelease(t, tc.policy, tc.stubs...)

			assertAccepted(t, plan, report, tc.conditions)
			if d, ok := findDiagnosticByCode(report, "unknown-collaborator"); ok {
				t.Errorf("unexpected diagnostic: %+v", d)
			}
		})
	}
}
