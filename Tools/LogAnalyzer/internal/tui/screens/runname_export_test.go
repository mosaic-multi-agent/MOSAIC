package screens_test

// Display names on the digest and findings export prompts: the name is in the
// heading, the pre-filled file name stays built from the run ID.

import (
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/tui/screens"
)

// exportPrompt is one of the two export prompts for one run.
type exportPrompt struct {
	title   string
	make    func(width int) *screens.ExportScreen
	file    string // pre-filled file name
	heading string // heading of an unnamed run
}

func exportPrompts() []exportPrompt {
	return []exportPrompt{
		{"digest", func(w int) *screens.ExportScreen { return screens.NewExportScreen(exportRun, w, paletteStyles()) },
			exportRun + ".digest.json", "Export run " + exportRun},
		{"findings", func(w int) *screens.ExportScreen {
			return screens.NewFindingsExportScreen(findingsRun, w, paletteStyles())
		},
			"findings-" + findingsRun + ".json", "Export findings of run " + findingsRun},
	}
}

func namedPrompt(p exportPrompt, width int, name string) *screens.ExportScreen {
	s := p.make(width)
	s.SetRunName(name)
	return s
}

func TestExportPrompt_HeadingShowsTheNameAndTheFileNameKeepsTheRunID(t *testing.T) {
	for _, p := range exportPrompts() {
		t.Run(p.title, func(t *testing.T) {
			colourOff(t)

			view := stripStyling(namedPrompt(p, tableW, releaseName).View(tableW, narrowH))

			assertContains(t, view, releaseName, p.file)
			assertNotContains(t, view, "release rehearsal.", "findings-release")
		})
	}
}

func TestExportPrompt_SubmittingANamedRunGivesTheRunIDPath(t *testing.T) {
	for _, p := range exportPrompts() {
		t.Run(p.title, func(t *testing.T) {
			s := namedPrompt(p, tableW, releaseName)

			press(s, "enter")

			if s.Action() != screens.ExportSubmit || s.Path() != p.file {
				t.Errorf("action = %v, path = %q, want submit of %q", s.Action(), s.Path(), p.file)
			}
		})
	}
}

func TestExportPrompt_TheNameStaysInTheHeadingWhileConfirmingAnOverwrite(t *testing.T) {
	for _, p := range exportPrompts() {
		t.Run(p.title, func(t *testing.T) {
			s := namedPrompt(p, tableW, releaseName)
			press(s, "enter")
			s.AskOverwrite()

			view := stripStyling(s.View(tableW, narrowH))

			assertContains(t, view, releaseName, p.file)
		})
	}
}

func TestExportPrompt_WithoutANameTheHeadingShowsTheRunID(t *testing.T) {
	for _, p := range exportPrompts() {
		t.Run(p.title, func(t *testing.T) {
			colourOff(t)

			view := stripStyling(namedPrompt(p, tableW, "").View(tableW, narrowH))

			assertContains(t, view, p.heading)
		})
	}
}

func TestExportPrompt_DifficultNamesKeepTheLayout(t *testing.T) {
	for _, p := range exportPrompts() {
		for _, d := range difficultNames() {
			t.Run(p.title+" "+d.title, func(t *testing.T) {
				named := namedPrompt(p, narrowW, d.name).View(narrowW, narrowH)
				unnamed := p.make(narrowW).View(narrowW, narrowH)

				assertLayoutKept(t, named, unnamed, d.visible)
				if !strings.Contains(stripStyling(named), p.file) {
					t.Errorf("pre-filled file name %q missing\n%s", p.file, stripStyling(named))
				}
			})
		}
	}
}
