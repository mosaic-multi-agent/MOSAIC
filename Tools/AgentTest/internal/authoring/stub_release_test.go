package authoring_test

// Parsing of a stub's release_when block.

import (
	"slices"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/domain"
)

// parseReleaseWhen parses a registry whose one stub has the given release_when
// value.
func parseReleaseWhen(value string) (domain.StubRegistry, authoring.Report) {
	doc := `{"schema_version":1,"test_id":"t","on_unmatched":"halt","stubs":[
	  {"match":{"tool":"Task","agent":"reviewer","invocation":1},
	   "release_when":` + value + `,
	   "response":{"status_code":"SUCCESS"}}]}`
	return authoring.ParseStubRegistry(authoring.Source{Path: "t.stubs.json", Data: []byte(doc)})
}

func TestParseStubRegistry_ReleaseWhen(t *testing.T) {
	cases := map[string]struct {
		value     string
		event     domain.ReleaseEvent
		direction domain.ArtifactDirection
		spellings []string
		match     int
	}{
		"started with a match number": {
			value:     `{"started":{"tool":"Task","agent":"planner","output_artifact":"Orchestration-{run_id}/Plan.md","match":2}}`,
			event:     domain.ReleaseOnStarted,
			direction: domain.ArtifactOutput,
			spellings: []string{"Orchestration-{run_id}/Plan.md"},
			match:     2,
		},
		"finished with spellings": {
			value:     `{"finished":{"tool":"Task","agent":"planner","input_artifact":["a.md","b.md"]}}`,
			event:     domain.ReleaseOnFinished,
			direction: domain.ArtifactInput,
			spellings: []string{"a.md", "b.md"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			reg, report := parseReleaseWhen(tc.value)

			if report.HasErrors() {
				t.Fatalf("unexpected errors: %v", report.Diagnostics)
			}
			got := reg.Stubs[0].ReleaseWhen
			if got == nil {
				t.Fatal("ReleaseWhen = nil, want the condition")
			}
			if len(got.Dispatches) != 1 {
				t.Fatalf("Dispatches = %+v, want one", got.Dispatches)
			}
			sel := got.Dispatches[0]
			if got.Event != tc.event || sel.Identity.AgentIdentity != "planner" || sel.Identity.ToolName != "Task" ||
				sel.Artifact.Direction != tc.direction || !slices.Equal(sel.Artifact.Spellings, tc.spellings) ||
				sel.Match != tc.match {
				t.Errorf("ReleaseWhen = %+v, want %s %s %v match %d", got, tc.event, tc.direction, tc.spellings, tc.match)
			}
		})
	}
}

func TestParseStubRegistry_ReleaseWhenWithoutTool_DefaultsToDispatch(t *testing.T) {
	reg, report := parseReleaseWhen(`{"started":{"agent":"planner","output_artifact":"a.md"}}`)

	if report.HasErrors() {
		t.Fatalf("unexpected errors: %v", report.Diagnostics)
	}
	got := reg.Stubs[0].ReleaseWhen
	if got == nil || len(got.Dispatches) != 1 || got.Dispatches[0].Identity.ToolName != "dispatch" {
		t.Errorf("ReleaseWhen = %+v, want tool %q", got, "dispatch")
	}
}

func TestParseStubRegistry_WithoutReleaseWhen_HasNoCondition(t *testing.T) {
	reg, report := parseStubMatch("")

	if report.HasErrors() || reg.Stubs[0].ReleaseWhen != nil {
		t.Errorf("ReleaseWhen = %+v, diagnostics = %v, want none", reg.Stubs[0].ReleaseWhen, report.Diagnostics)
	}
}

func TestParseStubRegistry_ReleaseWhenMistakes(t *testing.T) {
	const sel = `{"agent":"planner","output_artifact":"a.md"}`
	cases := map[string]struct{ value, code string }{
		"no event":      {`{}`, "missing-required-field"},
		"both events":   {`{"started":` + sel + `,"finished":` + sel + `}`, "malformed-field"},
		"unknown key":   {`{"started":` + sel + `,"after":` + sel + `}`, "unknown-field"},
		"no agent":      {`{"started":{"output_artifact":"a.md"}}`, "missing-required-field"},
		"no artifact":   {`{"started":{"agent":"planner"}}`, "missing-required-field"},
		"two artifacts": {`{"started":{"agent":"planner","output_artifact":"a.md","input_artifact":"b.md"}}`, "malformed-field"},
		"match zero":    {`{"started":{"agent":"planner","output_artifact":"a.md","match":0}}`, "malformed-field"},
		"unknown selector key": {
			`{"started":{"agent":"planner","output_artifact":"a.md","nth":2}}`, "unknown-field",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, report := parseReleaseWhen(tc.value)

			for _, d := range report.Diagnostics {
				if d.Code == tc.code && d.Severity == authoring.SeverityError {
					return
				}
			}
			t.Errorf("no %q error, got: %v", tc.code, report.Diagnostics)
		})
	}
}
