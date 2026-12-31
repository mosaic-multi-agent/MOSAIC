package screens_test

// Cost, tokens and likely rework on the detail page of the group comparison.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

type gcsSpend struct {
	tokens, perRunTokens, perDispatchTokens int64
	cents, perRunCents, perDispatchCents    int64
}

func gcsStats(cents int64, complete bool) domain.MoneyStats {
	return domain.MoneyStats{Basis: 1, Min: known(cents), Max: known(cents), Average: known(cents), Complete: complete}
}

func gcsSpending(s gcsSpend) domain.AgentTypeInGroup {
	in := gcsIn(gcsSuccessOnly, 3, gcsEnded(returned("SUCCESS", 10)))
	in.Figures.Figures.Totals = acrossTotals(s.cents, true)
	in.Figures.Figures.Totals.Tokens.Input = domain.Tokens(s.tokens)
	in.Figures.PerRunTokens = gcsRatio(s.perRunTokens, 1)
	in.Figures.PerRunMoney = gcsStats(s.perRunCents, true)
	in.PerDispatchTokens = gcsRatio(s.perDispatchTokens, 1)
	in.PerDispatchMoney = gcsStats(s.perDispatchCents, true)
	return in
}

// gcsReworked gives a group five rework dispatches of the given cost and share.
func gcsReworked(in domain.AgentTypeInGroup, cents int64, share domain.Ratio) domain.AgentTypeInGroup {
	in.LikelyRework = domain.LikelyReworkShare{
		Figures:  domain.GroupFigures{Invocations: 5, Totals: acrossTotals(cents, true)},
		Share:    share,
		Complete: true,
	}
	return in
}

// gcsCostCase has rework in the first group only; the second group's rework has
// no dispatch, so its amount carries no data while its share is 0.
func gcsCostCase() domain.GroupComparison {
	first := gcsReworked(gcsSpending(gcsSpend{12000, 4000, 1200, 1200, 400, 120}), 300, gcsRatio(1, 4))
	second := gcsSpending(gcsSpend{24000, 8000, 600, 3400, 1700, 340})
	second.LikelyRework = domain.LikelyReworkShare{Share: gcsRatio(0, 3400), Complete: true}
	return gcsComparison([]string{"Alpha", "Bravo"}, gcsType("coder", gcsSuccessOnly, first, second))
}

func TestGroupCompareDetail_ShowsTokenTotalsAndAverages(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsCostCase())

	gcsLineWithValues(t, view, "12000", "24000")
	gcsLineWithValues(t, view, "4000", "8000")
	gcsLineWithValues(t, view, "1200", "600")
}

func TestGroupCompareDetail_ShowsCostTotalsAndAverages(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsCostCase())

	gcsLineWithValues(t, view, "$12.00", "$34.00")
	assertRowLabel(t, view, "per run", "$4.00", "$17.00")
	assertRowLabel(t, view, "per dispatch", "$1.20", "$3.40")
	assertNotContains(t, view, "partial", screens.UnpricedMarker)
}

var averageLabelRE = regexp.MustCompile(`per run|per dispatch`)

// assertRowLabel checks that the line with the values is labelled want: by
// itself or by the nearest average label above it.
func assertRowLabel(t *testing.T, view, want string, values ...string) {
	t.Helper()
	line := gcsLineWithValues(t, view, values...)
	if line == "" {
		return
	}
	lines := viewLines(view)
	for i := slices.Index(lines, line); i >= 0; i-- {
		if label := averageLabelRE.FindString(strings.ToLower(lines[i])); label != "" {
			if label != want {
				t.Errorf("%v are labelled %q, want %q\n%s", values, label, want, view)
			}
			return
		}
	}
	t.Errorf("%v have no %q label\n%s", values, want, view)
}

func TestGroupCompareDetail_ShowsLikelyReworkAsAmountAndShare(t *testing.T) {
	colourOff(t)
	view := gcsDetail(gcsCostCase())

	gcsLineWithValues(t, view, "$3.00", "$0.00")
	gcsLineWithValues(t, view, "25%", "0%")
}

func TestGroupCompareDetail_LikelyReworkIsAnEstimateWithTheToolsNote(t *testing.T) {
	colourOff(t)
	for _, width := range []int{80, 100, wideW} {
		view := gcsView(gcsOpen(gcsCostCase(), 0, width, gcsHigh), width, gcsHigh)
		text := oneLine(view)

		assertContains(t, strings.ToLower(text), "rework", "estimate")
		assertContains(t, text, domain.ReworkLimitNote)
		assertFitsWidth(t, view, width)
	}
}

func TestGroupCompareDetail_AnUnknownReworkShareIsAbsentNotZero(t *testing.T) {
	colourOff(t)
	cmp := gcsCostCase()
	group := &cmp.Types[0].Groups[1]
	*group = gcsReworked(*group, 0, domain.Ratio{})
	group.LikelyRework.Figures.Totals.Money.Total = domain.MoneyValue{State: domain.MoneyUnpriced}

	view := gcsDetail(cmp)

	gcsLineWithValues(t, view, "$3.00", screens.UnpricedMarker)
	gcsLineWithValues(t, view, "25%", screens.AbsentMarker)
}

// assertMarkedPartial checks that only the first of two amounts on one line is
// marked as incomplete.
func assertMarkedPartial(t *testing.T, view, first, second string) {
	t.Helper()
	line := gcsLineWithValues(t, view, first, second)
	before, after, found := strings.Cut(line, second)
	if !found {
		return
	}
	if !strings.Contains(before, "partial") || strings.Contains(after, "partial") {
		t.Errorf("only %s must be marked partial: %q", first, line)
	}
}

func TestGroupCompareDetail_IncompleteCostsAreMarked(t *testing.T) {
	colourOff(t)
	cmp := gcsCostCase()
	first := &cmp.Types[0].Groups[0]
	first.Figures.Figures.Totals.Money.Complete = false
	first.Figures.PerRunMoney.Complete = false
	first.PerDispatchMoney.Complete = false

	view := gcsDetail(cmp)

	assertMarkedPartial(t, view, "$12.00", "$34.00")
	assertMarkedPartial(t, view, "$4.00", "$17.00")
	assertMarkedPartial(t, view, "$1.20", "$3.40")
}

func TestGroupCompareDetail_AShareOfIncompleteCostsIsMarked(t *testing.T) {
	colourOff(t)
	cmp := gcsCostCase()
	cmp.Types[0].Groups[0].LikelyRework.Complete = false

	view := gcsDetail(cmp)

	line := gcsLineWithValues(t, view, "25%", "0%")
	if !regexp.MustCompile(`25(\.0)?%[^$]*partial`).MatchString(line) {
		t.Errorf("the first group's share must be marked partial: %q", line)
	}
	if regexp.MustCompile(`\b0(\.0)?%.*partial`).MatchString(line) {
		t.Errorf("the second group's share must not be marked: %q", line)
	}
}

func TestGroupCompareDetail_AnIncompleteReworkAmountIsMarked(t *testing.T) {
	colourOff(t)
	cmp := gcsCostCase()
	cmp.Types[0].Groups[0].LikelyRework.Figures.Totals.Money.Complete = false

	view := gcsDetail(cmp)

	assertMarkedPartial(t, view, "$3.00", "$0.00")
}

func TestGroupCompareDetail_UnpricedCostShowsNoAmount(t *testing.T) {
	colourOff(t)
	cmp := gcsCostCase()
	second := &cmp.Types[0].Groups[1]
	unpriced := domain.MoneyValue{State: domain.MoneyUnpriced}
	second.Figures.Figures.Totals.Money = domain.CategoryMoney{Total: unpriced}

	view := gcsDetail(cmp)

	gcsLineWithValues(t, view, "$12.00", screens.UnpricedMarker)
}
