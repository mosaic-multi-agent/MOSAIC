package authoring_test

// Parsing of a release_when block that names several dispatches.

import (
	"reflect"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
)

const (
	firstSelector  = `{"agent":"planner","output_artifact":"a.md"}`
	secondSelector = `{"tool":"Task","agent":"writer","input_artifact":["b.md","x/b.md"],"match":2}`
)

func wantFirstSelector() domain.DispatchSelector {
	return domain.DispatchSelector{
		Identity: domain.CollaboratorIdentity{ToolName: "dispatch", AgentIdentity: "planner"},
		Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{"a.md"}},
	}
}

func wantSecondSelector() domain.DispatchSelector {
	return domain.DispatchSelector{
		Identity: domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "writer"},
		Artifact: domain.ArtifactRef{Direction: domain.ArtifactInput, Spellings: []string{"b.md", "x/b.md"}},
		Match:    2,
	}
}

func parsedCondition(t *testing.T, value string) domain.ReleaseCondition {
	t.Helper()
	reg, report := parseReleaseWhen(value)
	if report.HasErrors() {
		t.Fatalf("unexpected errors: %v", report.Diagnostics)
	}
	if reg.Stubs[0].ReleaseWhen == nil {
		t.Fatal("ReleaseWhen = nil, want the condition")
	}
	return *reg.Stubs[0].ReleaseWhen
}

func TestParseStubRegistry_ReleaseWhenList_KeepsEveryDispatchInOrder(t *testing.T) {
	for _, event := range []domain.ReleaseEvent{domain.ReleaseOnStarted, domain.ReleaseOnFinished} {
		t.Run(string(event), func(t *testing.T) {
			got := parsedCondition(t, `{"`+string(event)+`":[`+firstSelector+`,`+secondSelector+`]}`)

			want := domain.ReleaseCondition{
				Event:      event,
				Dispatches: []domain.DispatchSelector{wantFirstSelector(), wantSecondSelector()},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ReleaseWhen = %+v, want %+v", got, want)
			}
		})
	}
}

func TestParseStubRegistry_ReleaseWhenListOfOne_MeansTheSingleForm(t *testing.T) {
	list := parsedCondition(t, `{"started":[`+firstSelector+`]}`)
	single := parsedCondition(t, `{"started":`+firstSelector+`}`)

	if !reflect.DeepEqual(list, single) {
		t.Errorf("list = %+v, single = %+v, want equal", list, single)
	}
}

func TestParseStubRegistry_ReleaseWhenList_KeepsEqualEntries(t *testing.T) {
	got := parsedCondition(t, `{"finished":[`+firstSelector+`,`+firstSelector+`]}`)

	want := []domain.DispatchSelector{wantFirstSelector(), wantFirstSelector()}
	if !reflect.DeepEqual(got.Dispatches, want) {
		t.Errorf("Dispatches = %+v, want %+v", got.Dispatches, want)
	}
}

// assertMistake fails unless an error with the code is reported at the pointer,
// or below it when below is true.
func assertMistake(t *testing.T, report authoring.Report, code, pointer string, below bool) {
	t.Helper()
	for _, d := range report.Diagnostics {
		at := d.Pointer == pointer || (below && strings.HasPrefix(d.Pointer, pointer+"."))
		if d.Code == code && d.Severity == authoring.SeverityError && at {
			return
		}
	}
	t.Errorf("no %q error at %q, got: %+v", code, pointer, report.Diagnostics)
}

func TestParseStubRegistry_ReleaseWhenListMistakes(t *testing.T) {
	const at = "stubs[0].release_when.started"
	cases := map[string]struct {
		value, code, pointer string
		below                bool
	}{
		"empty list":   {`[]`, "malformed-field", at, false},
		"a string":     {`"planner"`, "malformed-field", at, false},
		"a number":     {`2`, "malformed-field", at, false},
		"string entry": {`[` + firstSelector + `,"writer"]`, "malformed-field", at + "[1]", false},
		"list entry":   {`[[` + firstSelector + `]]`, "malformed-field", at + "[0]", false},
		"null entry":   {`[` + firstSelector + `,null]`, "malformed-field", at + "[1]", false},
		"entry without agent": {
			`[` + firstSelector + `,{"output_artifact":"a.md"}]`, "missing-required-field", at + "[1]", true},
		"entry with an unknown key": {
			`[` + firstSelector + `,{"agent":"w","output_artifact":"a.md","nth":2}]`, "unknown-field", at + "[1]", true},
		"entry with match zero": {
			`[{"agent":"w","output_artifact":"a.md","match":0}]`, "malformed-field", at + "[0]", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, report := parseReleaseWhen(`{"started":` + tc.value + `}`)

			assertMistake(t, report, tc.code, tc.pointer, tc.below)
		})
	}
}

func TestParseStubRegistry_ReleaseWhenList_ReportsEveryBadEntry(t *testing.T) {
	_, report := parseReleaseWhen(`{"finished":[1,` + firstSelector + `,{"agent":"w"}]}`)

	assertMistake(t, report, "malformed-field", "stubs[0].release_when.finished[0]", false)
	assertMistake(t, report, "missing-required-field", "stubs[0].release_when.finished[2]", true)
}
