package main

// The composition root wires one saved-suite service, at one fixed location,
// and gives it to both frontends.

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mosaic-agent-test/internal/preflight"
	"mosaic-agent-test/internal/savedsuite"
)

const savedSuitesEnv = "MOSAIC_AGENT_TEST_SAVED_SUITES"

func TestSavedSuitesFolder_DefaultsBesideTheBinaryFromAnyCurrentFolder(t *testing.T) {
	t.Setenv(savedSuitesEnv, "")

	first := resolveWiringConfig(nil)
	t.Chdir(t.TempDir())
	second := resolveWiringConfig(nil)

	want := filepath.Join(first.SelfDir, "saved-suites")
	if first.SavedSuitesFolder != want {
		t.Errorf("SavedSuitesFolder = %q, want %q", first.SavedSuitesFolder, want)
	}
	if second.SavedSuitesFolder != want {
		t.Errorf("SavedSuitesFolder from another folder = %q, want %q", second.SavedSuitesFolder, want)
	}
}

func TestSavedSuitesFolder_FlagThenEnvironmentOverrideTheDefault(t *testing.T) {
	fromEnv, fromFlag := t.TempDir(), t.TempDir()
	tests := []struct {
		name string
		env  string
		args []string
		want string
	}{
		{"environment", fromEnv, nil, fromEnv},
		{"flag", "", []string{"--saved-suites", fromFlag}, fromFlag},
		{"flag with equals", "", []string{"--saved-suites=" + fromFlag}, fromFlag},
		{"flag beats environment", fromEnv, []string{"--saved-suites", fromFlag}, fromFlag},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(savedSuitesEnv, tc.env)

			got := resolveWiringConfig(tc.args).SavedSuitesFolder

			if got != tc.want {
				t.Errorf("SavedSuitesFolder = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSavedSuitesFolder_RelativeValueIsMadeAbsolute(t *testing.T) {
	for _, source := range []string{"flag", "environment"} {
		t.Run(source, func(t *testing.T) {
			t.Chdir(t.TempDir())
			cwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv(savedSuitesEnv, "")
			var args []string
			if source == "flag" {
				args = []string{"--saved-suites", "kept"}
			} else {
				t.Setenv(savedSuitesEnv, "kept")
			}

			got := resolveWiringConfig(args).SavedSuitesFolder

			if want := filepath.Join(cwd, "kept"); got != want {
				t.Errorf("SavedSuitesFolder = %q, want %q", got, want)
			}
		})
	}
}

func TestSelectFrontend_SavedSuitesValueIsNotACommand(t *testing.T) {
	bothTerminals := func() (bool, bool) { return true, true }

	got := selectFrontend([]string{"--saved-suites", "some-folder"}, bothTerminals)

	if got != FrontendTUI {
		t.Errorf("selectFrontend = %v, want %v", got, FrontendTUI)
	}
}

// savedSuitesDeps builds the real wiring over temporary folders only.
func savedSuitesDeps(t *testing.T, savedFolder string) Deps {
	t.Helper()
	d, err := buildDeps(WiringConfig{
		HarnessID:         "claude-code",
		FixtureRoot:       t.TempDir(),
		WorkspaceRoot:     t.TempDir(),
		SelfPath:          "C:/bin/mosaic-agent-test.exe",
		LoggerBundleDir:   t.TempDir(),
		CostToolPath:      "C:/bin/mosaic-log-analyzer.exe",
		CostTimeout:       30 * time.Second,
		Diag:              new(discardWriter),
		CatalogFolder:     t.TempDir(),
		DeployScratchRoot: t.TempDir(),
		SavedSuitesFolder: savedFolder,
	})
	if err != nil {
		t.Fatalf("buildDeps: %v", err)
	}
	if d.Sessions == nil {
		t.Fatal("buildDeps returned no saved-suite service")
	}
	return d
}

// saveOneSuite puts a saved suite into folder and returns its ID.
func saveOneSuite(t *testing.T, folder string) string {
	t.Helper()
	handles, err := savedsuite.NewStore(folder).Create([]savedsuite.Header{{
		SuiteID:   "main",
		StartedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	id := handles[0].Suite().Header.ID
	if err := handles[0].Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return id
}

func TestBuildDeps_SessionsUseTheConfiguredFolderAndToolVersion(t *testing.T) {
	folder := t.TempDir()
	id := saveOneSuite(t, folder)
	d := savedSuitesDeps(t, folder)

	list, err := d.Sessions.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].ID != id {
		t.Fatalf("List = %+v, want the one suite %q of the configured folder", list, id)
	}
	result, err := d.Sessions.Report(id)
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	if result.ToolVersion != ToolVersion {
		t.Errorf("report ToolVersion = %q, want %q", result.ToolVersion, ToolVersion)
	}
}

func TestBothFrontends_ReceiveTheSameSessionService(t *testing.T) {
	d := savedSuitesDeps(t, t.TempDir())

	cliOpts := cliOptions(d, io.Discard, io.Discard)
	tuiOpts, err := tuiOptions(d, nil)
	if err != nil {
		t.Fatalf("tuiOptions: %v", err)
	}

	if cliOpts.Sessions != d.Sessions {
		t.Error("the CLI did not receive the wired service")
	}
	if tuiOpts.Sessions != d.Sessions {
		t.Error("the TUI did not receive the wired service")
	}
	if cliOpts.WorkspaceRoot != d.WorkspaceRoot {
		t.Errorf("cli WorkspaceRoot = %q, want %q", cliOpts.WorkspaceRoot, d.WorkspaceRoot)
	}
	if tuiOpts.WorkspaceRoot != d.WorkspaceRoot {
		t.Errorf("tui WorkspaceRoot = %q, want %q", tuiOpts.WorkspaceRoot, d.WorkspaceRoot)
	}
	if tuiOpts.FixtureRoot != d.FixtureRoot {
		t.Errorf("tui FixtureRoot = %q, want %q", tuiOpts.FixtureRoot, d.FixtureRoot)
	}
}

// The plan of a suite that does not exist still names the catalogue folder the
// wiring resolved, which is what a run of the suite would use.
func TestSessionsPreflight_ResolvesTheCatalogFolderLikeARun(t *testing.T) {
	d := savedSuitesDeps(t, t.TempDir())
	saved := t.TempDir()
	override := t.TempDir()
	tests := []struct {
		name string
		in   preflight.Input
		want string
	}{
		{"none given", preflight.Input{}, d.CatalogFolder},
		{"of a saved suite", preflight.Input{CatalogFolder: saved}, saved},
		{"override", preflight.Input{Overrides: preflight.Overrides{CatalogFolder: &override}}, override},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.in
			in.SuitePath = filepath.Join(t.TempDir(), "absent.suite.yaml")
			in.HarnessID = d.HarnessID
			in.FixtureRoot = d.FixtureRoot

			plan, diagnostics, err := d.Sessions.Preflight(in)

			if err != nil {
				t.Fatalf("Preflight: %v", err)
			}
			if !diagnostics.HasErrors() {
				t.Error("an absent suite produced no diagnostics")
			}
			if plan.CatalogFolder != tc.want {
				t.Errorf("CatalogFolder = %q, want %q", plan.CatalogFolder, tc.want)
			}
		})
	}
}

func TestSessionsPreflight_UnknownHarnessIsAnError(t *testing.T) {
	d := savedSuitesDeps(t, t.TempDir())

	_, _, err := d.Sessions.Preflight(preflight.Input{HarnessID: "not-a-harness"})

	if err == nil {
		t.Error("Preflight with an unknown harness returned no error")
	}
}
