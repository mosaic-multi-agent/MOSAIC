package tui

// The block settings in the run configuration: their place after the maximum
// concurrent runs, their defaults, and that they reach the run.

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/suite"
)

var blockKinds = []SettingKind{SettingBlockAfter, SettingBlockMaxWait, SettingBlockTries}

// newTestBlockAfterScreen is a model on the first block setting screen.
func newTestBlockAfterScreen(t *testing.T) Model {
	t.Helper()
	m := NewModel(newFixtureOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))
	m = advanceToSettingsFlow(t, m)
	for _, want := range settingScreensAfterRetention {
		m, _ = pressEnterOnScreen(t, m)
		if m.Screen() != want {
			t.Fatalf("Screen() = %q, want %q", m.Screen(), want)
		}
		if want == ScreenBlockAfter {
			break
		}
	}
	return m
}

func pressAll(t *testing.T, m Model, keys string) Model {
	t.Helper()
	for _, r := range keys {
		m, _ = safeUpdate(t, m, keyMsg(string(r)))
	}
	return m
}

func settingDisplay(t *testing.T, m Model, kind SettingKind) string {
	t.Helper()
	for _, e := range m.SettingsEntries() {
		if e.Kind == kind {
			if e.Label == "" {
				t.Errorf("setting %q has no label", kind)
			}
			return e.Display
		}
	}
	t.Fatalf("SettingsEntries() has no %q", kind)
	return ""
}

func TestBlockSettings_AreListedAsSharedWithTheCLI(t *testing.T) {
	for _, kind := range blockKinds {
		if !slices.Contains(CLIParitySettingKinds, kind) {
			t.Errorf("CLIParitySettingKinds lacks %q", kind)
		}
	}
}

func TestBlockSettings_EntriesShowTheDefaults(t *testing.T) {
	m := NewModel(newFixtureOptions([]string{"suite-a.yaml"}, newFakeSuiteRunner()))

	for i, want := range []string{"5", "30m", "15"} {
		if got := settingDisplay(t, m, blockKinds[i]); !strings.Contains(got, want) {
			t.Errorf("display of %q = %q, want it to show %q", blockKinds[i], got, want)
		}
	}
}

func TestBlockSettings_ScreensFollowEachOtherBothWays(t *testing.T) {
	m := newTestBlockAfterScreen(t)
	assertStep := func(want Screen, shows string) {
		t.Helper()
		if m.Screen() != want {
			t.Fatalf("Screen() = %q, want %q", m.Screen(), want)
		}
		if view := safeView(t, m); !strings.Contains(view, shows) {
			t.Errorf("%q does not show %q:\n%s", want, shows, view)
		}
	}
	assertStep(ScreenBlockAfter, "5")
	m, _ = pressEnterOnScreen(t, m)
	assertStep(ScreenBlockMaxWait, "30m")
	m, _ = pressEnterOnScreen(t, m)
	assertStep(ScreenBlockTries, "15")

	m, _ = pressEscOnScreen(t, m)
	assertStep(ScreenBlockMaxWait, "30m")
	m, _ = pressEscOnScreen(t, m)
	assertStep(ScreenBlockAfter, "5")
	m, _ = pressEscOnScreen(t, m)
	assertStep(ScreenMaxConcurrentRuns, "Concurrent")
	m, _ = pressEnterOnScreen(t, m)
	assertStep(ScreenBlockAfter, "5")
}

func TestBlockSettings_EnteredValuesAreKeptAndDisplayed(t *testing.T) {
	m := newTestBlockAfterScreen(t)

	m = pressAll(t, m, "7\r10m\r4")
	m, _ = pressEscOnScreen(t, m) // leaves the tries unconfirmed
	m, _ = pressEscOnScreen(t, m)

	if m.Screen() != ScreenBlockAfter {
		t.Fatalf("Screen() = %q, want %q", m.Screen(), ScreenBlockAfter)
	}
	if got := settingDisplay(t, m, SettingBlockAfter); !strings.Contains(got, "7") {
		t.Errorf("display of failed launches = %q, want 7", got)
	}
	if got := settingDisplay(t, m, SettingBlockMaxWait); !strings.Contains(got, "10m") {
		t.Errorf("display of longest wait = %q, want 10m", got)
	}
	if got := settingDisplay(t, m, SettingBlockTries); !strings.Contains(got, "15") {
		t.Errorf("display of tries = %q, want the unchanged 15", got)
	}
}

func TestBlockSettings_AnInvalidValueKeepsTheScreen(t *testing.T) {
	m := newTestBlockAfterScreen(t)

	m = pressAll(t, m, "0\r")

	if m.Screen() != ScreenBlockAfter {
		t.Errorf("Screen() = %q after entering 0, want %q", m.Screen(), ScreenBlockAfter)
	}
}

// configure enters the three block settings and starts the run.
func configure(t *testing.T, s *liveScreen, after, maxWait, tries string) {
	t.Helper()
	for _, want := range settingScreensAfterRetention {
		s.press(t, keyType(tea.KeyEnter))
		if s.model.Screen() != want {
			t.Fatalf("Screen() = %q, want %q", s.model.Screen(), want)
		}
		if want == ScreenBlockAfter {
			break
		}
	}
	for _, value := range []string{after, maxWait, tries} {
		for _, r := range value {
			s.press(t, keyMsg(string(r)))
		}
		s.press(t, keyType(tea.KeyEnter))
	}
}

// startedBlocks is the block settings each of the n suites of the queue was
// started with, with the defaults for the zero fields.
func startedBlocks(t *testing.T, s *liveScreen, n int) []domain.BlockSettings {
	t.Helper()
	if len(s.sessions.started) != 1 || len(s.sessions.started[0]) != n {
		t.Fatalf("started = %v, want one queue of %d suites", s.sessions.started, n)
	}
	d := domain.DefaultBlockSettings()
	var blocks []domain.BlockSettings
	for _, started := range s.sessions.started[0] {
		got := started.Block
		if got.FailedLaunches == 0 {
			got.FailedLaunches = d.FailedLaunches
		}
		if got.LongestWait == 0 {
			got.LongestWait = d.LongestWait
		}
		if got.Tries == 0 {
			got.Tries = d.Tries
		}
		blocks = append(blocks, got)
	}
	return blocks
}

func TestBlockSettings_ConfirmedDefaultsReachTheRun(t *testing.T) {
	s := newTestLiveScreen(t, newTestLiveSessions(t), "a.yaml")

	configure(t, s, "", "", "")
	s.nextRun(t)

	want := domain.BlockSettings{FailedLaunches: 5, LongestWait: 30 * time.Minute, Tries: 15}
	if got := startedBlocks(t, s, 1)[0]; got != want {
		t.Errorf("block settings = %+v, want %+v", got, want)
	}
}

func TestBlockSettings_EnteredValuesReachEverySuiteOfTheQueue(t *testing.T) {
	s := newTestLiveScreen(t, newTestLiveSessions(t), "a.yaml", "b.yaml")

	configure(t, s, "2", "30s", "1")
	s.nextRun(t)

	want := domain.BlockSettings{FailedLaunches: 2, LongestWait: 30 * time.Second, Tries: 1}
	for i, got := range startedBlocks(t, s, 2) {
		if got != want {
			t.Errorf("block settings of suite %d = %+v, want %+v", i+1, got, want)
		}
	}
}

func TestBlockSettings_EnteredValuesChangeTheBlockBehaviour(t *testing.T) {
	sessions := newTestLiveSessions(t)
	sessions.block = domain.BlockSettings{} // run with what was entered
	s := newTestLiveScreen(t, sessions, "a.yaml")

	configure(t, s, "2", "30s", "1")

	s.nextRun(t).failLaunch()
	s.nextRun(t).failLaunch() // one failure does not block
	if wait := s.waitsForTry(t); wait != 30*time.Second {
		t.Errorf("wait before the try = %v, want the longest wait of 30s", wait)
	}
	s.assertNoRun(t)
	s.press(t, keyMsg("t"))
	s.nextRun(t).failLaunch() // the only try
	s.until(t, ScreenResults)
	if got := sessions.endReasons(); !slices.Equal(got, []suite.EndReason{suite.EndBlocked}) {
		t.Errorf("suite ended %v, want blocked after one try", got)
	}
}
