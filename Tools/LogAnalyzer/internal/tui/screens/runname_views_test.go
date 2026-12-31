package screens_test

// Display names in the per-run views, the Session screen included, and long or
// unusual names on every screen that names a run.

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-common/tui/kit/textwidth"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

const (
	namedRunID   = "20260101T120000Z-aaaa"
	releaseName  = "release rehearsal"
	narrowW      = 80
	narrowH      = 24
	nameHeadRows = 1
)

// runNameView is a per-run view built from a run carrying the given name.
type runNameView struct {
	title string
	run   func() domain.RunReport
	make  func(run domain.RunReport, w, h int) screens.Screen
}

func runNameViews() []runNameView {
	var out []runNameView
	for _, v := range allFrameViews() {
		run, build := v.run, v.make
		out = append(out, runNameView{v.tab, func() domain.RunReport { return run },
			func(r domain.RunReport, w, h int) screens.Screen { return build(r, w, h, paletteStyles()) }})
	}
	return append(out,
		runNameView{"Context", contextRun, func(r domain.RunReport, w, h int) screens.Screen {
			return screens.NewContextScreen(r, w, h, paletteStyles())
		}},
		runNameView{"Session", contextRun, func(r domain.RunReport, w, h int) screens.Screen {
			return screens.NewSessionScreen(r, r.Context.Orchestrator.Actor, screens.ScreenContext, w, h, paletteStyles())
		}},
	)
}

// named returns the view's run under the fixed run ID and the given name.
func (v runNameView) named(name string) domain.RunReport {
	run := v.run()
	run.Run = domain.NamedRun(namedRunID)
	run.DisplayName = name
	return run
}

func headerLine(t *testing.T, view string) string {
	t.Helper()
	return framedLines(t, view)[nameHeadRows-1]
}

func assertNameThenID(t *testing.T, header, name string) {
	t.Helper()
	at, id := strings.Index(header, name), strings.Index(header, namedRunID)
	if at < 0 || id < 0 || at >= id {
		t.Errorf("header %q must show %q followed by the run ID %s", header, name, namedRunID)
	}
}

func TestPerRunViews_HeaderOfANamedRunShowsNameThenRunID(t *testing.T) {
	for _, v := range runNameViews() {
		for _, width := range []int{narrowW, tableW} {
			t.Run(fmt.Sprintf("%s at %d columns", v.title, width), func(t *testing.T) {
				view := v.make(v.named(releaseName), width, tallH).View(width, tallH)

				assertNameThenID(t, headerLine(t, view), releaseName)
			})
		}
	}
}

func TestPerRunViews_ARunInProgressShowsNameRunIDAndInProgressMark(t *testing.T) {
	for _, v := range runNameViews() {
		t.Run(v.title, func(t *testing.T) {
			run := v.named(releaseName)
			run.Provisional = true

			header := headerLine(t, v.make(run, tableW, tallH).View(tableW, tallH))

			assertNameThenID(t, header, releaseName)
			assertContains(t, header, screens.ProvisionalLabel)
		})
	}
}

func TestPerRunViews_NameAndRunIDStayWhileAnOverlayIsOpen(t *testing.T) {
	for _, v := range runNameViews() {
		for overlay, key := range map[string]string{"help": screens.KeyHelp, "findings": screens.KeyFindings} {
			t.Run(v.title+" "+overlay, func(t *testing.T) {
				view := press(v.make(v.named(releaseName), tableW, tallH), key).View(tableW, tallH)

				assertNameThenID(t, headerLine(t, view), releaseName)
			})
		}
	}
}

func TestPerRunViews_HeaderOfAnUnnamedRunShowsItsRunIDOnce(t *testing.T) {
	for _, v := range runNameViews() {
		t.Run(v.title, func(t *testing.T) {
			header := headerLine(t, v.make(v.named(""), tableW, tallH).View(tableW, tallH))

			if n := strings.Count(header, namedRunID); n != 1 {
				t.Errorf("header must show the run ID once, got %d: %q", n, header)
			}
		})
	}
}

func TestPerRunViews_FindingsScopeCarriesTheDisplayName(t *testing.T) {
	for _, v := range runNameViews() {
		for _, name := range []string{releaseName, ""} {
			t.Run(v.title+" "+name, func(t *testing.T) {
				s := v.make(v.named(name), tableW, tallH)
				s.View(tableW, tallH)
				scoped, ok := s.(interface{ FindingsScope() screens.FindingsScope })
				if !ok {
					t.Fatalf("view has no findings scope")
				}

				scope := scoped.FindingsScope()

				if scope.Name != name || scope.Label != namedRunID {
					t.Errorf("scope = {Label: %q, Name: %q}, want {%q, %q}", scope.Label, scope.Name, namedRunID, name)
				}
			})
		}
	}
}

// difficultName is a name that needs care, with the start of it that must still
// be recognisable on screen.
type difficultName struct {
	title   string
	name    string
	visible string
}

func difficultNames() []difficultName {
	wide := strings.Repeat("\u6570\u636e", 80)
	return []difficultName{
		{"very long", "migration " + strings.Repeat("of the billing tables ", 20), "migration"},
		{"wide characters", wide, "\u6570\u636e"},
		{"control characters", "nightly\nbuild\r\n\tone\x07two\x1b[2Jthree", "nightly build"},
	}
}

// assertLayoutKept checks that the named view fits the terminal, has as many
// lines as the unnamed one, shows the name and passes no control character on.
func assertLayoutKept(t *testing.T, named, unnamed, visible string) {
	t.Helper()
	assertWithinBounds(t, named, narrowW, narrowH)
	if got, want := len(viewLines(named)), len(viewLines(unnamed)); got != want {
		t.Errorf("named view has %d lines, unnamed %d\n%s", got, want, stripStyling(named))
	}
	assertContains(t, stripStyling(named), visible)
	if strings.ContainsAny(named, "\r\t\x07") || strings.Contains(named, "\x1b[2J") {
		t.Errorf("control characters of the name reached the view: %q", named)
	}
}

func TestDifficultNames_PerRunViewsKeepTheirLayoutAndTheRunID(t *testing.T) {
	for _, v := range runNameViews() {
		for _, d := range difficultNames() {
			t.Run(v.title+" "+d.title, func(t *testing.T) {
				named := v.make(v.named(d.name), narrowW, narrowH).View(narrowW, narrowH)
				unnamed := v.make(v.named(""), narrowW, narrowH).View(narrowW, narrowH)

				assertLayoutKept(t, named, unnamed, d.visible)
				assertNameThenID(t, headerLine(t, named), d.visible)
				if w := textwidth.Of(headerLine(t, named)); w > narrowW {
					t.Errorf("header is %d cells wide", w)
				}
			})
		}
	}
}

func TestDifficultNames_ALongNameKeepsTheInProgressMarkOfTheHeader(t *testing.T) {
	long := difficultNames()[0]
	for _, v := range runNameViews() {
		t.Run(v.title, func(t *testing.T) {
			run := v.named(long.name)
			run.Provisional = true

			header := headerLine(t, v.make(run, narrowW, narrowH).View(narrowW, narrowH))

			assertNameThenID(t, header, long.visible)
			assertContains(t, header, screens.ProvisionalLabel)
			if w := textwidth.Of(header); w > narrowW {
				t.Errorf("header is %d cells wide", w)
			}
		})
	}
}

func TestDifficultNames_RunsListKeepsItsLayout(t *testing.T) {
	for _, d := range difficultNames() {
		t.Run(d.title, func(t *testing.T) {
			report := namedListReport()
			report.Runs[0].DisplayName, report.Runs[2].DisplayName = d.name, ""
			plain := namedListReport()
			plain.Runs[0].DisplayName, plain.Runs[2].DisplayName = "", ""

			assertLayoutKept(t, runsView(report, narrowW, narrowH), runsView(plain, narrowW, narrowH), d.visible)
		})
	}
}

func TestDifficultNames_AcrossRunsKeepsItsLayout(t *testing.T) {
	for _, d := range difficultNames() {
		t.Run(d.title, func(t *testing.T) {
			report := acrossReport()
			report.AcrossRuns.Runs[0].DisplayName = d.name

			assertLayoutKept(t, newAcross(report, narrowW, narrowH).View(narrowW, narrowH),
				newAcross(acrossReport(), narrowW, narrowH).View(narrowW, narrowH), d.visible)
		})
	}
}

func TestDifficultNames_ComparisonKeepsItsLayoutAndNamesBothSides(t *testing.T) {
	for _, d := range difficultNames() {
		t.Run(d.title, func(t *testing.T) {
			named := newCompare(namedComparison(d.name, d.name), narrowW, narrowH).View(narrowW, narrowH)
			unnamed := newCompare(compareFixture(), narrowW, narrowH).View(narrowW, narrowH)

			assertLayoutKept(t, named, unnamed, d.visible)
			head := stripStyling(named)
			assertContains(t, head, "A "+d.visible, "B "+d.visible)
		})
	}
}
