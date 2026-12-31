package screens_test

// The CSV export prompt (heading, suggested name, validation, confirmation) and
// the key hints of the screens that offer the export.

import (
	"regexp"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

func newCSVExport(scope screens.CSVScope) *screens.ExportScreen {
	return screens.NewCSVExportScreen(scope, 120, paletteStyles())
}

func csvExportView(t *testing.T, scope screens.CSVScope) string {
	t.Helper()
	colourOff(t)
	return stripStyling(newCSVExport(scope).View(120, 24))
}

func assertViewMatches(t *testing.T, view, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(view) {
		t.Errorf("view does not match %q\n%s", pattern, view)
	}
}

func assertNotAnotherExport(t *testing.T, view string) {
	t.Helper()
	assertNotContains(t, view, ".digest.json", "findings", "Digest")
}

func TestCSVExportScreen_SelectedRunsAreStatedOfHowMany(t *testing.T) {
	view := csvExportView(t, screens.CSVScope{Runs: 2, Total: 5})

	assertContains(t, view, "CSV", screens.DefaultRunsCSVName)
	assertViewMatches(t, view, `\b2\b[^\n]*\bof\b[^\n]*\b5\b`)
	assertNotAnotherExport(t, view)
}

func TestCSVExportScreen_AllRunsAreStatedAsAll(t *testing.T) {
	view := csvExportView(t, screens.CSVScope{Runs: 5, Total: 5})

	assertContains(t, view, "CSV", screens.DefaultRunsCSVName)
	assertViewMatches(t, view, `(?i)\ball\b[^\n]*\bruns\b`)
	assertNotAnotherExport(t, view)
}

func TestCSVExportScreen_ComparedGroupsAreNamed(t *testing.T) {
	view := csvExportView(t, screens.CSVScope{Total: 5, Groups: []string{"SCL", "KPA"}})

	assertContains(t, view, "CSV", screens.DefaultGroupsCSVName, "SCL", "KPA")
	assertNotContains(t, view, screens.DefaultRunsCSVName)
	assertNotAnotherExport(t, view)
}

func TestCSVExportScreen_EnterSubmitsTheSuggestedName(t *testing.T) {
	cases := map[string]screens.CSVScope{
		"runs.csv":   {Runs: 3, Total: 3},
		"groups.csv": {Total: 3, Groups: []string{"SCL", "KPA"}},
	}
	for want, scope := range cases {
		t.Run(want, func(t *testing.T) {
			s := newCSVExport(scope)

			press(s, "enter")

			assertSubmitted(t, s, want)
		})
	}
}

func TestCSVExportScreen_AcceptsCSVNamesOfAnyCase(t *testing.T) {
	for _, name := range []string{"notes.csv", "out/dir/all.CSV", "a.digest.csv"} {
		t.Run(name, func(t *testing.T) {
			s := newCSVExport(screens.CSVScope{Runs: 1, Total: 1})
			typeReplacing(s, len(screens.DefaultRunsCSVName), name)

			press(s, "enter")

			assertSubmitted(t, s, name)
		})
	}
}

func TestCSVExportScreen_RefusesOtherNamesAndStaysOpen(t *testing.T) {
	for _, name := range []string{"", "runs.json", "runs.txt", "runs", ".csv"} {
		t.Run("name="+name, func(t *testing.T) {
			colourOff(t)
			s := newCSVExport(screens.CSVScope{Runs: 1, Total: 1})
			typeReplacing(s, len(screens.DefaultRunsCSVName), name)

			press(s, "enter")

			if s.Action() != screens.ExportNone {
				t.Errorf("action = %v, want none for %q", s.Action(), name)
			}
			assertContains(t, stripStyling(s.View(120, 24)), "CSV")
		})
	}
}

func TestCSVExportScreen_EscCancels(t *testing.T) {
	s := newCSVExport(screens.CSVScope{Runs: 1, Total: 1})

	press(s, "esc")

	if s.Action() != screens.ExportCancel {
		t.Errorf("action = %v, want cancel", s.Action())
	}
}

func TestCSVExportScreen_AnExistingFileIsReplacedOnlyOnYes(t *testing.T) {
	cases := map[string]screens.ExportAction{
		"y": screens.ExportOverwrite, "n": screens.ExportDecline, "esc": screens.ExportDecline,
	}
	for key, want := range cases {
		t.Run(key, func(t *testing.T) {
			colourOff(t)
			s := newCSVExport(screens.CSVScope{Runs: 1, Total: 1})
			press(s, "enter")
			s.Reset()
			s.AskOverwrite()
			assertContains(t, strings.ToLower(stripStyling(s.View(120, 24))), "overwrite")

			press(s, key)

			if s.Action() != want {
				t.Errorf("action after %q = %v, want %v", key, s.Action(), want)
			}
		})
	}
}

// csvKeyHint matches a key list entry of the CSV export key.
var csvKeyHint = regexp.MustCompile(`(^|\s)x:?\s+(?i:export|csv)`)

func assertCSVKeyListed(t *testing.T, s screens.Screen) {
	t.Helper()
	if help := s.Help(); !csvKeyHint.MatchString(help) {
		t.Errorf("short help must list the CSV export key: %q", help)
	}
	press(s, screens.KeyHelp)
	if view := stripStyling(s.View(160, 80)); !strings.Contains(view, "CSV") {
		t.Errorf("help overlay must list the CSV export\n%s", view)
	}
	press(s, "esc")
}

func TestCSVExportKey_IsListedOnTheRunsList(t *testing.T) {
	colourOff(t)

	assertCSVKeyListed(t, screens.NewRunsScreen(acrossReport(), 160, 80, paletteStyles()))
}

func TestCSVExportKey_IsListedOnBothAcrossRunsPages(t *testing.T) {
	colourOff(t)
	s := newAcross(acrossReport(), 160, 80)
	t.Run("tables", func(t *testing.T) { assertCSVKeyListed(t, s) })
	press(s, screens.KeyToggleView)
	t.Run("reasons", func(t *testing.T) { assertCSVKeyListed(t, s) })
}

func TestCSVExportKey_IsListedOnEveryGroupComparisonPage(t *testing.T) {
	colourOff(t)
	codes := []string{"SUCCESS"}
	in := gcsIn(codes, 1, gcsEnded(domain.StatusCount{Code: "SUCCESS", Dispatches: 1}))
	s := gcsScreen(gcsComparison([]string{"SCL", "KPA"}, gcsType("alpha", codes, in, in)), 160, 80)

	t.Run("overview", func(t *testing.T) { assertCSVKeyListed(t, s) })
	press(s, "enter")
	t.Run("detail", func(t *testing.T) { assertCSVKeyListed(t, s) })
	press(s, screens.KeyToggleView)
	t.Run("reasons", func(t *testing.T) { assertCSVKeyListed(t, s) })
}

func TestCSVExportScreen_LongGroupNamesFitANarrowPage(t *testing.T) {
	colourOff(t)
	scope := screens.CSVScope{Total: 9, Groups: []string{
		strings.Repeat("alpha-", 12), strings.Repeat("bravo-", 12), strings.Repeat("delta-", 12),
		"charlie group", "echo group", "foxtrot group", "golf group", "hotel group",
	}}

	view := screens.NewCSVExportScreen(scope, 60, paletteStyles()).View(60, 24)

	assertFitsWidth(t, view, 60)
	assertFits(t, view, 24)
	assertContains(t, stripStyling(view), "CSV", screens.DefaultGroupsCSVName)
}
