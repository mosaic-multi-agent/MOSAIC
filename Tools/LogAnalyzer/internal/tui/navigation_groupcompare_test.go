package tui

// Comparing run groups through the model: choosing the groups, opening the view,
// going back, and figures that follow the current report and groups.

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const thirdGroup = "Extra"

// addDispatch gives run one closed dispatch of the agent type with the status.
func addDispatch(run *domain.RunAggregate, agentType, status string) {
	n := len(run.Activity.Invocations) + 1
	start := time.Date(2026, 1, 2, 10, n, 0, 0, time.UTC)
	actor := domain.ActorRef{
		Kind:     domain.ActorAgentInstance,
		Instance: domain.AgentInstanceID(fmt.Sprintf("%s#%d", agentType, n)),
		Type:     agentType,
	}
	run.Agents = append(run.Agents, domain.ActorAggregate{
		Actor:       actor,
		Invocations: []domain.InvocationUsage{{Model: exportModel, Usage: domain.TokenUsage{Input: domain.Tokens(100)}}},
	})
	run.Activity.Invocations = append(run.Activity.Invocations, domain.Invocation{
		Actor: actor, State: domain.InvocationClosed, StatusCode: status,
		StartedAt: start, EndedAt: start.Add(time.Second), EndEvents: 1,
	})
}

// comparableStore has three runs: "alpha" is 1 of 2 SUCCESS in the first, 1 of 1
// in the second and absent from the third, which only has "beta".
func comparableStore() *tuiFakeDigestStore {
	store := newTestDigestStore(false)
	store.digest.Aggregate.Runs = append(store.digest.Aggregate.Runs, exportTestRun(selectionRunC))
	runs := store.digest.Aggregate.Runs
	addDispatch(&runs[0], "alpha", "SUCCESS")
	addDispatch(&runs[0], "alpha", "BLOCKED")
	addDispatch(&runs[1], "alpha", "SUCCESS")
	addDispatch(&runs[2], "beta", "SUCCESS")
	return store
}

// withGroupOf creates a group of exactly these runs, from the runs list.
func withGroupOf(t *testing.T, m Model, name string, ids ...string) Model {
	t.Helper()
	m = press(m, screens.KeyClearSelection)
	return withGroup(t, selectRuns(t, m, ids...), name)
}

// twoGroupModel is the runs list with the first run in one group and the second
// run in another.
func twoGroupModel(t *testing.T) Model {
	t.Helper()
	m := newExportModel(t, comparableStore())
	m = withGroupOf(t, m, firstGroup, exportRunA)
	return withGroupOf(t, m, secondGroup, exportRunB)
}

func compareFromGroups(t *testing.T, m Model) Model {
	t.Helper()
	m = press(onGroups(t, m), screens.KeyCompare)
	assertOn(t, m, screens.ScreenGroupCompare)
	return m
}

// overviewRow are the percentages, counts and missing markers of a type's row.
func overviewRow(t *testing.T, m Model, agentType string) string {
	t.Helper()
	re := regexp.MustCompile(`\d+%?|missing`)
	for _, line := range strings.Split(m.View(), "\n") {
		if at := strings.Index(line, agentType); at >= 0 {
			values := re.FindAllString(line[at+len(agentType):], -1)
			slices.Sort(values)
			return strings.Join(values, " ")
		}
	}
	t.Fatalf("no row of type %q\n%s", agentType, m.View())
	return ""
}

func assertRow(t *testing.T, m Model, agentType string, values ...string) {
	t.Helper()
	slices.Sort(values)
	if got, want := overviewRow(t, m, agentType), strings.Join(values, " "); got != want {
		t.Errorf("row %q shows %q, want %q\n%s", agentType, got, want, m.View())
	}
}

func TestGroupComparison_OpensForAllGroupsWithoutAChoice(t *testing.T) {
	m := compareFromGroups(t, twoGroupModel(t))

	assertViewHas(t, m, firstGroup, secondGroup)
	assertRow(t, m, "alpha", "50%", "2", "100%", "1")
}

func TestGroupComparison_ComparesOnlyTheChosenGroups(t *testing.T) {
	m := withGroupOf(t, twoGroupModel(t), thirdGroup, selectionRunC)
	m = onGroups(t, m)
	m = press(m, screens.KeySelectRun) // the first group
	m = press(press(press(m, "j"), "j"), screens.KeySelectRun)

	m = press(m, screens.KeyCompare)

	assertOn(t, m, screens.ScreenGroupCompare)
	assertViewHas(t, m, firstGroup, thirdGroup)
	assertViewLacks(t, m, secondGroup)
	assertRow(t, m, "alpha", "50%", "2", "missing")
	assertRow(t, m, "beta", "missing", "100%", "1")
}

func TestGroupComparison_AnEmptyGroupHasItsColumnWithEveryTypeMissing(t *testing.T) {
	m := twoGroupModel(t)
	m = pressType(onGroups(t, m), tea.KeyEnter)
	m = pressType(press(m, screens.KeyDelete), tea.KeyEsc)
	m = pressType(m, tea.KeyEsc)

	m = compareFromGroups(t, m)

	assertViewHas(t, m, firstGroup, secondGroup)
	assertRow(t, m, "alpha", "missing", "100%", "1")
}

func TestGroupComparison_OneGroupIsNotEnough(t *testing.T) {
	m := withGroupOf(t, newExportModel(t, comparableStore()), firstGroup, exportRunA)

	m = press(onGroups(t, m), screens.KeyCompare)

	assertOn(t, m, screens.ScreenGroups)
	assertViewHas(t, m, "two groups")
}

func TestGroupComparison_EscReturnsToTheGroupsScreenThenTheRunsList(t *testing.T) {
	m := compareFromGroups(t, twoGroupModel(t))

	m = pressType(pressType(m, tea.KeyEnter), tea.KeyEsc)
	assertOn(t, m, screens.ScreenGroupCompare)

	m = pressType(m, tea.KeyEsc)
	assertOn(t, m, screens.ScreenGroups)
	assertViewHas(t, m, firstGroup, secondGroup)

	m = pressType(m, tea.KeyEsc)
	assertOnScreen(t, m, screenRuns)
}

func TestGroupComparison_FollowsARenameAndAMemberChange(t *testing.T) {
	const renamed = "Renamed"
	m := pressType(compareFromGroups(t, twoGroupModel(t)), tea.KeyEsc)

	m = eraseText(press(m, screens.KeyRenameGroup), len(firstGroup))
	m = pressType(typeText(m, renamed), tea.KeyEnter)
	m = pressType(m, tea.KeyEsc)
	m = selectRuns(t, press(m, screens.KeyClearSelection), exportRunB)
	m = press(onGroups(t, m), screens.KeyAddToGroup)
	m = press(m, screens.KeyCompare)

	assertOn(t, m, screens.ScreenGroupCompare)
	assertViewHas(t, m, renamed)
	assertViewLacks(t, m, firstGroup)
	assertRow(t, m, "alpha", "67%", "3", "100%", "1")
}

func TestGroupComparison_UsesTheReportOfTheLatestRepricing(t *testing.T) {
	m := pressType(pressType(compareFromGroups(t, twoGroupModel(t)), tea.KeyEsc), tea.KeyEsc)

	changed := comparableStore()
	addDispatch(&changed.digest.Aggregate.Runs[1], "alpha", "BLOCKED")
	updated, _ := m.Update(pricingEditDoneMsg{result: app.PricingEditResult{
		Outcome: app.PricingEditSaved, Report: analyzedReport(t, changed),
	}})
	m = compareFromGroups(t, asModel(updated))

	assertRow(t, m, "alpha", "50%", "2", "50%", "2")
}

func TestGroupComparison_OpensTheReasonCodesOfATypeAndGoesBack(t *testing.T) {
	store := comparableStore()
	invocations := store.digest.Aggregate.Runs[0].Activity.Invocations
	invocations[len(invocations)-1].ReasonCodes = domain.NewStatusReasonCodes([]string{"tests.false_green"}, nil)
	m := newExportModel(t, store)
	m = withGroupOf(t, m, firstGroup, exportRunA)
	m = compareFromGroups(t, withGroupOf(t, m, secondGroup, exportRunB))

	m = press(pressType(m, tea.KeyEnter), screens.KeyToggleView)
	assertOn(t, m, screens.ScreenGroupCompare)
	assertViewHas(t, m, "false_green", firstGroup, secondGroup)

	m = pressType(m, tea.KeyEsc)
	assertViewHas(t, m, "Returned statuses")
	m = pressType(pressType(m, tea.KeyEsc), tea.KeyEsc)
	assertOn(t, m, screens.ScreenGroups)
}

// analyzedReport is the report the service makes of the store's digest.
func analyzedReport(t *testing.T, store *tuiFakeDigestStore) domain.Report {
	t.Helper()
	svc := app.New(app.Deps{
		Source:      &tuiFakeLogSource{},
		Reader:      &tuiFakeEventReader{},
		Pricing:     &tuiFakePricingStore{path: "/test/pricing.yaml"},
		Digests:     store,
		Clock:       &tuiFakeClock{},
		Interaction: &tuiFakeInteraction{},
		ToolVersion: "test",
	})
	res, err := svc.Analyze(context.Background(), app.Request{ExplicitPath: exportSource})
	if err != nil || res.Outcome != app.OutcomeReport {
		t.Fatalf("setup: Analyze outcome=%v err=%v", res.Outcome, err)
	}
	return res.Report
}
