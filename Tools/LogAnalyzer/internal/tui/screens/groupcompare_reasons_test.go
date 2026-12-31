package screens_test

// The reason-code page of the group comparison: codes by level and status, and
// what it says about unknown, missing and badly formatted codes.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const gcsReasonWidth = 120

var gcsReasonValueRE = regexp.MustCompile(`\bunknown\b|` + gcsValueRE.String())

// gcsReasonValues is gcsValues with "unknown" read as a value too.
func gcsReasonValues(line string) []string {
	var out []string
	for _, v := range gcsReasonValueRE.FindAllString(line, -1) {
		v = strings.ReplaceAll(v, ",", "")
		if strings.HasSuffix(v, ".0%") {
			v = strings.TrimSuffix(v, ".0%") + "%"
		}
		out = append(out, v)
	}
	return out
}

// gcsCodeRE matches the line of a level, labelled with its full code or with
// its last part only.
func gcsCodeRE(code string) *regexp.Regexp {
	at := strings.LastIndex(code, ".")
	prefix := ""
	if at >= 0 {
		prefix = `(?:` + regexp.QuoteMeta(code[:at+1]) + `)?`
	}
	return regexp.MustCompile(`^\W*` + prefix + regexp.QuoteMeta(code[at+1:]) + `(\s|$)`)
}

// gcsCodeLine returns the index and text of the line of a level.
func gcsCodeLine(t *testing.T, view, code string) (int, string) {
	t.Helper()
	re := gcsCodeRE(code)
	for i, line := range viewLines(view) {
		if re.MatchString(line) {
			return i, line
		}
	}
	t.Fatalf("no line of the code %q\n%s", code, view)
	return 0, ""
}

// gcsAnyLevelRE matches the line of any level: codes are lowercase, statuses
// are not.
var gcsAnyLevelRE = regexp.MustCompile(`^\W*[a-z]`)

// gcsFindStatusLine looks for the status between the level's line and the next
// level's line.
func gcsFindStatusLine(t *testing.T, view, code, status string) (string, bool) {
	t.Helper()
	at, _ := gcsCodeLine(t, view, code)
	re := regexp.MustCompile(`^\W*` + status + `\b`)
	for _, line := range viewLines(view)[at+1:] {
		if gcsAnyLevelRE.MatchString(line) {
			break
		}
		if re.MatchString(line) {
			return line, true
		}
	}
	return "", false
}

// gcsStatusLine returns the line of a status the level was reported with.
func gcsStatusLine(t *testing.T, view, code, status string) string {
	t.Helper()
	line, found := gcsFindStatusLine(t, view, code, status)
	if !found {
		t.Fatalf("no %s line of the code %q\n%s", status, code, view)
	}
	return line
}

func assertReasonCells(t *testing.T, line string, cells ...[]string) {
	t.Helper()
	assertCellValues(t, line, gcsReasonValues(line), cells...)
}

// gcsLevels holds two groups with 20 and 40 returns of known codes. The two
// codes under "tests" add up to more than "tests" itself in the first group,
// because one return carried both.
func gcsLevels() domain.GroupComparison {
	falseGreen := gcsReason("tests.false_green", []int{4, 2}, gcsStatuses(gcsWith("BLOCKED", 4, 2)))
	flaky := gcsReason("tests.flaky", []int{5, 0},
		gcsStatuses(gcsWith("SUCCESS", 2, 0), gcsWith("BLOCKED", 3, 0)))
	tests := gcsReason("tests", []int{8, 2},
		gcsStatuses(gcsWith("SUCCESS", 2, 0), gcsWith("BLOCKED", 6, 2)), falseGreen, flaky)
	unclear := gcsReason("design.unclear", []int{18, 30}, gcsStatuses(gcsWith("BLOCKED", 18, 30)))
	design := gcsReason("design", []int{18, 30}, gcsStatuses(gcsWith("BLOCKED", 18, 30)), unclear)
	return gcsComparison([]string{"Alpha", "Bravo"}, gcsReasonType("coder",
		[]domain.ComparedReason{design, tests},
		gcsCounts(20, 7, 3, 11), gcsCounts(40, 13, 9, 17)))
}

func gcsReasonView(cmp domain.GroupComparison) string {
	return gcsView(gcsOpenReasons(cmp, 0, gcsReasonWidth, gcsHigh), gcsReasonWidth, gcsHigh)
}

// gcsFlat is the page as one line, for statements that wrap.
func gcsFlat(view string) string {
	return strings.Join(strings.Fields(view), " ")
}

func TestGroupCompareReasons_ShowsCountAndShareOfEachLevelPerGroup(t *testing.T) {
	colourOff(t)
	view := gcsReasonView(gcsLevels())

	cases := map[string][][]string{
		"tests":             {cell("8", "40%"), cell("2", "5%")},
		"tests.false_green": {cell("4", "20%"), cell("2", "5%")},
		"tests.flaky":       {cell("5", "25%"), cell("0", "0%")},
		"design":            {cell("18", "90%"), cell("30", "75%")},
		"design.unclear":    {cell("18", "90%"), cell("30", "75%")},
	}
	for code, cells := range cases {
		_, line := gcsCodeLine(t, view, code)
		assertReasonCells(t, line, cells...)
	}
	assertContains(t, view, "coder", "Alpha", "Bravo")
}

func TestGroupCompareReasons_ShowsEveryStatusALevelWasReportedWith(t *testing.T) {
	colourOff(t)
	view := gcsReasonView(gcsLevels())

	cases := []struct {
		code, status string
		cells        [][]string
	}{
		{"tests", "SUCCESS", [][]string{cell("2", "10%"), cell("0", "0%")}},
		{"tests", "BLOCKED", [][]string{cell("6", "30%"), cell("2", "5%")}},
		{"tests.false_green", "BLOCKED", [][]string{cell("4", "20%"), cell("2", "5%")}},
		{"tests.flaky", "SUCCESS", [][]string{cell("2", "10%"), cell("0", "0%")}},
		{"tests.flaky", "BLOCKED", [][]string{cell("3", "15%"), cell("0", "0%")}},
		{"design.unclear", "BLOCKED", [][]string{cell("18", "90%"), cell("30", "75%")}},
	}
	for _, c := range cases {
		assertReasonCells(t, gcsStatusLine(t, view, c.code, c.status), c.cells...)
	}
	for _, code := range []string{"design", "design.unclear", "tests.false_green"} {
		if line, found := gcsFindStatusLine(t, view, code, "SUCCESS"); found {
			t.Errorf("%q was never reported with SUCCESS, but has the line %q\n%s", code, line, view)
		}
	}
}

func TestGroupCompareReasons_ListsParentsBeforeTheirIndentedChildren(t *testing.T) {
	colourOff(t)
	view := gcsReasonView(gcsLevels())

	var at []int
	indent := map[string]int{}
	for _, code := range []string{"design", "design.unclear", "tests", "tests.false_green", "tests.flaky"} {
		i, line := gcsCodeLine(t, view, code)
		at = append(at, i)
		indent[code] = len(line) - len(strings.TrimLeft(line, " "))
	}

	if !slices.IsSorted(at) {
		t.Errorf("levels are on lines %v, want parents before children in code order\n%s", at, view)
	}
	for _, c := range [][2]string{{"design", "design.unclear"}, {"tests", "tests.false_green"}, {"tests", "tests.flaky"}} {
		if indent[c[1]] <= indent[c[0]] {
			t.Errorf("%q must be indented more than %q\n%s", c[1], c[0], view)
		}
	}
}

func TestGroupCompareReasons_SharesUseTheWholePercentRule(t *testing.T) {
	colourOff(t)
	code := gcsReason("tests", []int{1, 1}, gcsStatuses(gcsWith("BLOCKED", 1, 1)))
	cmp := gcsComparison([]string{"Alpha", "Bravo"}, gcsReasonType("coder",
		[]domain.ComparedReason{code}, gcsCounts(8, 0, 0, 0), gcsCounts(300, 0, 0, 0)))

	_, line := gcsCodeLine(t, gcsReasonView(cmp), "tests")

	assertReasonCells(t, line, cell("1", "13%"), cell("1", "<1%"))
}

func TestGroupCompareReasons_CountsReturnsWithoutCodeBadlyFormattedAndUnknownPerGroup(t *testing.T) {
	colourOff(t)
	view := gcsReasonView(gcsLevels())

	cases := []struct {
		name, label string
		counts      []string
	}{
		{"without a code", `(?i)^\W*[a-z ]*without\b`, []string{"7", "13"}},
		{"badly formatted", `(?i)^\W*[a-z ]*(badly|malformed)`, []string{"3", "9"}},
		{"unknown codes", `(?i)^\W*[a-z ]*unknown\b`, []string{"11", "17"}},
	}
	for _, c := range cases {
		re := regexp.MustCompile(c.label)
		found := slices.ContainsFunc(viewLines(view), func(line string) bool {
			return re.MatchString(line) && gcsSubsequence(gcsValues(line), c.counts)
		})
		if !found {
			t.Errorf("no line of returns %s holds %v by group\n%s", c.name, c.counts, view)
		}
	}
}

func TestGroupCompareReasons_AGroupWithoutKnownCodesShowsWhyInsteadOfAShare(t *testing.T) {
	colourOff(t)
	code := gcsReason("tests", []int{5, 0, 0, 0}, gcsStatuses(gcsWith("BLOCKED", 5, 0, 0, 0)))
	cmp := gcsComparison([]string{"Alpha", "Bravo", "Cedar", "Delta"}, gcsReasonType("coder",
		[]domain.ComparedReason{code},
		gcsCounts(10, 5, 0, 30), nil, gcsCounts(0, 0, 0, 6), gcsCounts(0, 0, 0, 0)))
	view := gcsReasonView(cmp)

	_, level := gcsCodeLine(t, view, "tests")
	for _, line := range []string{level, gcsStatusLine(t, view, "tests", "BLOCKED")} {
		// A count of zero beside the word is not a share and may or may not show.
		got := slices.DeleteFunc(gcsReasonValues(line), func(v string) bool { return v == "0" })
		assertCellValues(t, line, got,
			cell("5", "50%"), cell("missing"), cell("unknown"), cell(screens.AbsentMarker))
	}
}

func TestGroupCompareReasons_OnlyUnknownCodesAreNeverZeroPercent(t *testing.T) {
	colourOff(t)
	cmp := gcsComparison([]string{"Alpha", "Bravo"}, gcsReasonType("coder", nil,
		gcsCounts(0, 0, 0, 6), gcsCounts(0, 0, 0, 8)))

	view := gcsReasonView(cmp)

	gcsLineWithValues(t, view, "6", "8")
	if regexp.MustCompile(`\b0%`).MatchString(view) {
		t.Errorf("unknown codes must not read as 0%%\n%s", view)
	}
}

func TestGroupCompareReasons_TypeWithoutAnyCodeStillCountsItsReturns(t *testing.T) {
	colourOff(t)
	cmp := gcsComparison([]string{"Alpha", "Bravo"}, gcsReasonType("coder", nil,
		gcsCounts(9, 9, 0, 0), gcsCounts(4, 4, 0, 0)))

	view := gcsReasonView(cmp)

	assertContains(t, view, "coder", "Alpha", "Bravo")
	gcsLineWithValues(t, view, "9", "4")
}

func TestGroupCompareReasons_ATypeAbsentFromAGroupIsMissingEvenWithoutCodes(t *testing.T) {
	colourOff(t)
	cmp := gcsComparison([]string{"Alpha", "Bravo"}, gcsReasonType("coder", nil,
		gcsCounts(9, 9, 0, 0), nil))

	view := gcsReasonView(cmp)

	assertContains(t, view, "missing")
	assertNotContains(t, view, gcsDetailSection)
}

func TestGroupCompareReasons_StatesTheBaseAndThatSharesCanExceed100Percent(t *testing.T) {
	colourOff(t)
	text := gcsFlat(gcsReasonView(gcsLevels()))

	for name, pattern := range map[string]string{
		"the base is returns with known codes":    `(?i)(base|percent\w*|share\w*)[^.]{0,80}\bknown (reason )?codes`,
		"the base includes returns without code":  `(?i)includ\w+ [^.]{0,30}without (a )?(reason )?code`,
		"the shares can add up to more than 100%": `(?i)(more than|over|above|exceed\w*) 100 ?(%|percent)`,
		"one return can have several codes":       `(?i)(several|more than one|multiple) (reason )?codes`,
	} {
		if !regexp.MustCompile(pattern).MatchString(text) {
			t.Errorf("the page must state that %s\n%s", name, text)
		}
	}
}
