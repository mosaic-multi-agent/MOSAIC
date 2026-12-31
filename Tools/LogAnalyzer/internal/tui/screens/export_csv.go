package screens

// The CSV export prompt: what it covers, the suggested file name and the key
// entry of the screens that offer the export.

import (
	"fmt"
	"strings"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/pathutil"
	"mosaic-common/tui/widgets"

	"mosaic-log-analyzer/internal/domain"
)

// Suggested file names of a CSV export.
const (
	DefaultRunsCSVName   = "runs.csv"
	DefaultGroupsCSVName = "groups.csv"
)

// csvExportTitle is the title of the CSV export page.
const csvExportTitle = "Log Analyzer -- Export CSV"

// csvEntryLines are the body lines kept free below the heading for the path
// entry and its error message.
const csvEntryLines = 5

// csvKeyEntry is the short help entry of the screens that offer the export.
var csvKeyEntry = tuicommon.HelpEntry{Key: KeyExportCSV, Desc: "export CSV"}

// CSVScope says what a CSV export covers, for the heading and the suggested file
// name.
type CSVScope struct {
	Runs   int      // runs covered, when Groups is empty
	Total  int      // loaded named runs
	Groups []string // compared groups
}

// NewCSVExportScreen returns an ExportScreen with the contract of the findings
// export, validated by domain.IsCSVFileName.
func NewCSVExportScreen(scope CSVScope, width int, styles Styles) *ExportScreen {
	input := widgets.NewTextInput("CSV file path:", "path"+domain.CSVFileSuffix, width, textInputStyles(styles))
	input.SetValidate(validateCSVPath)
	name := DefaultRunsCSVName
	if len(scope.Groups) > 0 {
		name = DefaultGroupsCSVName
	}
	input.SetValue(name)
	return &ExportScreen{input: input, width: width, styles: styles, csv: &scope}
}

func validateCSVPath(s string) error {
	p := pathutil.NormalizeInput(s)
	if p == "" {
		return errEmptyPath
	}
	if !domain.IsCSVFileName(p) {
		return errString("path must end in " + domain.CSVFileSuffix)
	}
	return nil
}

// coverage says what the export holds.
func (c CSVScope) coverage() string {
	switch {
	case len(c.Groups) > 0:
		return "Export the compared groups as CSV: " + strings.Join(c.Groups, ", ")
	case c.Runs < c.Total:
		return fmt.Sprintf("Export %d selected of %s as CSV", c.Runs, countLabel(c.Total, "run"))
	}
	return "Export all runs as CSV"
}

// headingLines are the heading of the page. The coverage of a CSV export is
// wrapped and cut so that the entry below it stays on the page.
func (s *ExportScreen) headingLines(width, height int) []string {
	if s.csv == nil {
		return []string{s.styles.Subtitle.Render(s.heading())}
	}
	lines := WrapText(s.csv.coverage(), width)
	if room := max(PageBodyHeight(height)-csvEntryLines, 1); len(lines) > room {
		lines = append(lines[:room-1], "...")
	}
	for i, l := range lines {
		lines[i] = s.styles.Subtitle.Render(l)
	}
	return lines
}
