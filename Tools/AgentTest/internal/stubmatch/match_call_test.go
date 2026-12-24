package stubmatch_test

// Choosing a stub by the artifact a dispatch carries: stubs that name an
// artifact count only the dispatches that carry it, win over stubs that name
// none, and two that fit equally well are reported as ambiguous.

import (
	"strings"
	"testing"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/stubmatch"
)

const choiceRunID = "run-7"

func planner() domain.CollaboratorIdentity {
	return domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "planner"}
}

func planPath(area string) string {
	return "Orchestration-" + choiceRunID + "/" + area + "/Plan.md"
}

func outputStub(invocation int, response string, spellings ...string) domain.Stub {
	stub := stubFor(planner(), invocation, response)
	stub.Match.Artifact = domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: spellings}
	return stub
}

func generalStub(invocation int, response string) domain.Stub {
	return stubFor(planner(), invocation, response)
}

// planning is the n-th dispatch of the run, writing the given artifacts.
func planning(seq int, outputs ...string) dispatches.Dispatch {
	return dispatches.Dispatch{
		Seq:      seq,
		Identity: planner(),
		Message: domain.TaskMessage{
			OutputArtifacts: outputs,
			Extraction:      domain.ExtractionParsed,
		},
	}
}

// callFor answers last, a dispatch of the planner preceded by earlier. Every
// dispatch here is the planner's, so its overall call number is one more than
// the number of earlier ones.
func callFor(last dispatches.Dispatch, earlier ...dispatches.Dispatch) stubmatch.Call {
	return stubmatch.Call{
		Dispatch: last,
		Ordinal:  len(earlier) + 1,
		Earlier:  earlier,
		RunID:    choiceRunID,
	}
}

func assertChosen(t *testing.T, result stubmatch.Result, response string) {
	t.Helper()
	if !result.Matched || len(result.Ambiguous) != 0 {
		t.Fatalf("Matched = %v, Ambiguous = %+v, want one chosen stub", result.Matched, result.Ambiguous)
	}
	if got := string(result.Stub.Response); got != response {
		t.Errorf("chosen reply = %s, want %s", got, response)
	}
}

func twoAreas() domain.StubRegistry {
	billing := outputStub(1, `"billing-1"`, planPath("Billing"))
	billing.SideEffects = []domain.FileEffect{{Path: "billing.md"}}
	catalog := outputStub(1, `"catalog-1"`, planPath("Catalog"))
	catalog.SideEffects = []domain.FileEffect{{Path: "catalog.md"}}
	return registryWith(billing, catalog,
		outputStub(2, `"billing-2"`, planPath("Billing")),
		outputStub(2, `"catalog-2"`, planPath("Catalog")),
	)
}

func TestMatchCall_TwoAreasInEitherOrder_EachGetsItsOwnReplyAndFiles(t *testing.T) {
	cases := []struct {
		name  string
		first string
		then  string
	}{
		{name: "billing first", first: "Billing", then: "Catalog"},
		{name: "catalog first", first: "Catalog", then: "Billing"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reg := twoAreas()
			first := planning(1, planPath(tc.first))

			a := stubmatch.MatchCall(reg, callFor(first))
			b := stubmatch.MatchCall(reg, callFor(planning(2, planPath(tc.then)), first))

			for area, result := range map[string]stubmatch.Result{tc.first: a, tc.then: b} {
				lower := strings.ToLower(area)
				assertChosen(t, result, `"`+lower+`-1"`)
				if effects := result.Stub.SideEffects; len(effects) != 1 || effects[0].Path != lower+".md" {
					t.Errorf("%s files = %+v, want %s.md", area, effects, lower)
				}
			}
		})
	}
}

func TestMatchCall_SecondCallForOneArea_GetsItsSecondStubRegardlessOfTheOther(t *testing.T) {
	billing1 := planning(1, planPath("Billing"))
	catalog1 := planning(2, planPath("Catalog"))
	catalog2 := planning(3, planPath("Catalog"))

	result := stubmatch.MatchCall(twoAreas(),
		callFor(planning(4, planPath("Billing")), billing1, catalog1, catalog2))

	assertChosen(t, result, `"billing-2"`)
}

func TestMatchCall_ARefusedEarlierDispatchCounts(t *testing.T) {
	refused := planning(1, planPath("Billing"))
	refused.Refused, refused.Finished = true, true

	result := stubmatch.MatchCall(twoAreas(), callFor(planning(2, planPath("Billing")), refused))

	assertChosen(t, result, `"billing-2"`)
}

func TestMatchCall_AnEarlierUnreadableDispatchDoesNotCountForAnArtifactStub(t *testing.T) {
	unreadable := planning(1, planPath("Billing"))
	unreadable.Message.Extraction = domain.ExtractionDegraded

	result := stubmatch.MatchCall(twoAreas(), callFor(planning(2, planPath("Billing")), unreadable))

	assertChosen(t, result, `"billing-1"`)
}

func TestMatchCall_AnotherAgentsEarlierDispatchOfTheArtifactDoesNotCount(t *testing.T) {
	other := planning(1, planPath("Billing"))
	other.Identity = researcher()

	result := stubmatch.MatchCall(twoAreas(), stubmatch.Call{
		Dispatch: planning(2, planPath("Billing")),
		Ordinal:  1,
		Earlier:  []dispatches.Dispatch{other},
		RunID:    choiceRunID,
	})

	assertChosen(t, result, `"billing-1"`)
}

func TestMatchCall_ADispatchThatLeavesOutTheRunFolderFitsTheStub(t *testing.T) {
	result := stubmatch.MatchCall(twoAreas(), callFor(planning(1, "Catalog/Plan.md")))

	assertChosen(t, result, `"catalog-1"`)
}

func TestMatchCall_AnyOfSeveralSpellingsFits(t *testing.T) {
	reg := registryWith(outputStub(1, `"billing"`, "docs/billing.md", "Billing.md"))

	result := stubmatch.MatchCall(reg, callFor(planning(1, "Billing.md")))

	assertChosen(t, result, `"billing"`)
}

func TestMatchCall_InputArtifactStubMatchesOnInputsOnly(t *testing.T) {
	stub := generalStub(1, `"reviewed"`)
	stub.Match.Artifact = domain.ArtifactRef{Direction: domain.ArtifactInput, Spellings: []string{planPath("Billing")}}
	reg := registryWith(stub)
	reading := planning(1)
	reading.Message.InputArtifacts = []string{planPath("Billing")}

	assertChosen(t, stubmatch.MatchCall(reg, callFor(reading)), `"reviewed"`)

	writing := stubmatch.MatchCall(reg, callFor(planning(1, planPath("Billing"))))
	if writing.Matched {
		t.Errorf("a dispatch that only writes the artifact matched %s", writing.Stub.Response)
	}
}

func TestMatchCall_AnArtifactStubWinsOverAGeneralOne(t *testing.T) {
	reg := registryWith(
		generalStub(1, `"general"`),
		outputStub(1, `"billing"`, planPath("Billing")),
	)

	result := stubmatch.MatchCall(reg, callFor(planning(1, planPath("Billing"))))

	assertChosen(t, result, `"billing"`)
}

func TestMatchCall_AGeneralStubCountsDispatchesAnsweredByArtifactStubs(t *testing.T) {
	reg := registryWith(
		outputStub(1, `"billing"`, planPath("Billing")),
		generalStub(1, `"general-1"`),
		generalStub(2, `"general-2"`),
	)

	result := stubmatch.MatchCall(reg,
		callFor(planning(2, planPath("Catalog")), planning(1, planPath("Billing"))))

	assertChosen(t, result, `"general-2"`)
}

func TestMatchCall_NoArtifactEntryForThisCallNumber_FallsBackToTheGeneralStub(t *testing.T) {
	reg := registryWith(
		outputStub(1, `"billing-1"`, planPath("Billing")),
		generalStub(2, `"general-2"`),
	)

	result := stubmatch.MatchCall(reg,
		callFor(planning(2, planPath("Billing")), planning(1, planPath("Billing"))))

	assertChosen(t, result, `"general-2"`)
}

func TestMatchCall_NoArtifactEntryAndNoGeneralStub_FollowsTheUnmatchedPolicy(t *testing.T) {
	second := callFor(planning(2, planPath("Billing")), planning(1, planPath("Billing")))

	t.Run("halt", func(t *testing.T) {
		reg := registryWith(outputStub(1, `"billing-1"`, planPath("Billing")))

		result := stubmatch.MatchCall(reg, second)

		if result.Matched || result.Policy != domain.UnmatchedHalt || len(result.Ambiguous) != 0 {
			t.Errorf("result = %+v, want unmatched under %q", result, domain.UnmatchedHalt)
		}
	})

	t.Run("generic response", func(t *testing.T) {
		reg := registryWith(outputStub(1, `"billing-1"`, planPath("Billing")))
		reg.OnUnmatched = domain.UnmatchedGenericResponse
		reg.GenericResponse = []byte(`"generic"`)

		result := stubmatch.MatchCall(reg, second)

		if result.Matched || string(result.GenericResponse) != `"generic"` {
			t.Errorf("result = %+v, want the generic response", result)
		}
	})
}

func TestMatchCall_TwoEquallyFittingArtifactStubs_AreAmbiguous(t *testing.T) {
	reg := registryWith(
		outputStub(1, `"by-full-path"`, planPath("Billing")),
		outputStub(1, `"by-short-path"`, "Billing/Plan.md", "other.md"),
		generalStub(1, `"general"`),
	)
	reg.OnUnmatched = domain.UnmatchedGenericResponse
	reg.GenericResponse = []byte(`"generic"`)

	result := stubmatch.MatchCall(reg, callFor(planning(1, "Billing/Plan.md")))

	if result.Matched {
		t.Errorf("Matched = true (%s), want no stub picked silently", result.Stub.Response)
	}
	if len(result.GenericResponse) != 0 {
		t.Errorf("generic response = %s, want none for an ambiguous call", result.GenericResponse)
	}
	if len(result.Ambiguous) != 2 {
		t.Fatalf("Ambiguous = %+v, want both fitting stubs", result.Ambiguous)
	}
	got := []string{string(result.Ambiguous[0].Response), string(result.Ambiguous[1].Response)}
	if !(got[0] == `"by-full-path"` && got[1] == `"by-short-path"`) &&
		!(got[1] == `"by-full-path"` && got[0] == `"by-short-path"`) {
		t.Errorf("Ambiguous replies = %v, want the two artifact stubs", got)
	}
}

func TestMatchCall_AStubForEachOfTwoArtifactsOfOneDispatch_IsAmbiguous(t *testing.T) {
	result := stubmatch.MatchCall(twoAreas(),
		callFor(planning(1, planPath("Billing"), planPath("Catalog"))))

	if result.Matched || len(result.Ambiguous) != 2 {
		t.Errorf("result = %+v, want both artifact stubs reported as ambiguous", result)
	}
}

func TestMatchCall_ADispatchWithNoArtifactStubToFit_UsesTheGeneralStub(t *testing.T) {
	unreadable := planning(1, planPath("Billing"))
	unreadable.Message.Extraction = domain.ExtractionDegraded
	cases := map[string]dispatches.Dispatch{
		"no artifacts":       planning(1),
		"another artifact":   planning(1, "Search/Plan.md"),
		"unreadable message": unreadable,
	}

	for name, dispatch := range cases {
		t.Run(name, func(t *testing.T) {
			reg := registryWith(
				outputStub(1, `"billing"`, planPath("Billing")),
				generalStub(1, `"general"`),
			)

			assertChosen(t, stubmatch.MatchCall(reg, callFor(dispatch)), `"general"`)
		})
	}
}

func TestMatchCall_AnotherAgentsArtifactStubIsNotChosen(t *testing.T) {
	other := outputStub(1, `"other"`, planPath("Billing"))
	other.Match.Identity = researcher()

	result := stubmatch.MatchCall(registryWith(other), callFor(planning(1, planPath("Billing"))))

	if result.Matched {
		t.Errorf("matched %s, want unmatched", result.Stub.Response)
	}
}

func TestMatch_IgnoresStubsThatNameAnArtifact(t *testing.T) {
	reg := registryWith(
		outputStub(1, `"billing"`, planPath("Billing")),
		generalStub(1, `"general"`),
	)

	result := stubmatch.Match(reg, planner(), 1)

	assertChosen(t, result, `"general"`)
}

func TestLabel_NamesAgentArtifactAndCallNumber(t *testing.T) {
	label := stubmatch.Label(outputStub(7, `"x"`, "Billing/Plan.md"))

	for _, want := range []string{"planner", "Billing/Plan.md", "7"} {
		if !strings.Contains(label, want) {
			t.Errorf("Label = %q, want it to contain %q", label, want)
		}
	}
}
