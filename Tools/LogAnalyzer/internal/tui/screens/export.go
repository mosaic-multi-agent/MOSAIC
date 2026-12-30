package screens

import (
	tea "github.com/charmbracelet/bubbletea"

	tuicommon "mosaic-common/tui"
	"mosaic-common/tui/pathutil"
	"mosaic-common/tui/widgets"

	"mosaic-log-analyzer/internal/domain"
)

// Contract constants for the digest export action.
const ScreenExport ScreenID = "export"

const (
	KeyExportRun = "e" // export the selected / shown run
	KeyExportAll = "E" // export all runs
	KeyExportCSV = "x" // export the runs or compared groups as CSV
)

// exportKeysHelp is the help fragment that lists the export keys.
const exportKeysHelp = KeyExportRun + " export run  " + KeyExportAll + " export all"

// DefaultAllRunsDigestName is the pre-filled file name when exporting all runs.
const DefaultAllRunsDigestName = "runs" + domain.DigestFileSuffix

// ExportAction is what the export screen asks its host to do next.
type ExportAction uint8

const (
	ExportNone      ExportAction = iota // nothing requested yet
	ExportSubmit                        // a valid path was entered; export without overwriting
	ExportOverwrite                     // the user confirmed replacing the existing file
	ExportCancel                        // the user left the path entry
	ExportDecline                       // the user declined to overwrite
)

// ExportScreen asks for the digest file path and, when the file already
// exists, for confirmation before overwriting.
//
// Navigation contract:
//   - Enter on a valid path -> Action() == ExportSubmit, Path() returns it.
//   - Esc on path entry     -> Action() == ExportCancel.
//   - After AskOverwrite or AskUpdate: y -> ExportOverwrite; n or Esc -> ExportDecline.
//   - With a display-name entry (OfferDisplayName): tab, shift+tab, up and down
//     switch entries; Enter in either submits both and Esc in either cancels.
type ExportScreen struct {
	runID   string // "" = all runs
	runName string // display name shown in the heading; "" = none
	input   *widgets.TextInput
	name    nameEntry
	width   int // width the screen was created for
	styles  Styles
	confirm bool
	// otherRuns is the number of runs an update of the target keeps; 0 = the
	// question is about replacing the file.
	otherRuns int
	action    ExportAction
	path      string
	// findings marks the findings export, which has its own title and heading.
	findings bool
	// csv is what a CSV export covers; nil for the other exports.
	csv *CSVScope
	pageChrome
}

// NewExportScreen creates the export screen for one run (runID) or, with an
// empty runID, for all runs. The path is pre-filled with a default file name.
func NewExportScreen(runID string, width int, styles Styles) *ExportScreen {
	input := widgets.NewTextInput("Digest file path:", "path"+domain.DigestFileSuffix, width, textInputStyles(styles))
	input.SetValidate(validateDigestPath)
	if runID == "" {
		input.SetValue(DefaultAllRunsDigestName)
	} else {
		input.SetValue(runID + domain.DigestFileSuffix)
	}
	return &ExportScreen{runID: runID, input: input, width: width, styles: styles}
}

func validateDigestPath(s string) error {
	p := pathutil.NormalizeInput(s)
	if p == "" {
		return errEmptyPath
	}
	if !domain.IsDigestFileName(p) {
		return errString("path must end in " + domain.DigestFileSuffix)
	}
	return nil
}

// ID implements Screen.
func (s *ExportScreen) ID() ScreenID { return ScreenExport }

// Init implements Screen.
func (s *ExportScreen) Init() tea.Cmd { return s.input.Init() }

// Update implements Screen.
func (s *ExportScreen) Update(msg tea.Msg) (Screen, tea.Cmd) {
	if s.confirm {
		if key, ok := msg.(tea.KeyMsg); ok && !s.help.handle(key.String()) {
			switch key.String() {
			case "y", "Y":
				s.action = ExportOverwrite
			case "n", "N", "esc":
				s.action = ExportDecline
			}
		}
		return s, nil
	}
	cmd := s.updateEntries(msg)
	switch {
	case s.input.Back() || (s.name.input != nil && s.name.input.Back()):
		s.action = ExportCancel
	case s.input.Done():
		s.path = pathutil.NormalizeInput(s.input.Value())
		s.action = ExportSubmit
	}
	return s, cmd
}

// View implements Screen.
func (s *ExportScreen) View(width, height int) string {
	body := s.headingLines(width, height)
	page := Page{Title: s.title(), Keys: s.entryKeys()}
	if !s.confirm {
		body = append(body, s.entryLines(width)...)
		return RenderPage(page, body, width, height, s.styles)
	}
	warning := s.styles.Theme.Style(tuicommon.RoleSignalWarning)
	for _, l := range WrapText(s.confirmQuestion(), width) {
		body = append(body, warning.Render(l))
	}
	page.Keys, page.Help = s.confirmKeys(), true
	return s.render(page, s.confirmGroups(), body, width, height, s.styles)
}

func (s *ExportScreen) title() string {
	if s.csv != nil {
		return csvExportTitle
	}
	if s.findings {
		return findingsExportTitle
	}
	return exportTitle
}

func (s *ExportScreen) heading() string {
	if s.runID == "" {
		if s.findings {
			return "Export findings"
		}
		return "Export all runs"
	}
	run := s.runName
	if run == "" {
		run = s.runID
	}
	if s.findings {
		return "Export findings of run " + run
	}
	return "Export run " + run
}

// Help implements Screen.
func (s *ExportScreen) Help() string {
	if s.confirm {
		return leadHelp("", s.confirmKeys())
	}
	return leadHelp("", s.entryKeys())
}

// AskOverwrite switches to the overwrite confirmation for the submitted path.
func (s *ExportScreen) AskOverwrite() {
	s.confirm = true
	s.otherRuns = 0
	s.action = ExportNone
}

// Action reports what the user asked for since the last Reset.
func (s *ExportScreen) Action() ExportAction { return s.action }

// Path returns the entered, normalized path; valid once Action is ExportSubmit.
func (s *ExportScreen) Path() string { return s.path }

// RunID returns the run being exported, or "" for all runs.
func (s *ExportScreen) RunID() string { return s.runID }

// Reset clears the requested action.
func (s *ExportScreen) Reset() {
	s.action = ExportNone
	s.input.Reset()
	if s.name.input != nil {
		s.name.input.Reset()
	}
}
