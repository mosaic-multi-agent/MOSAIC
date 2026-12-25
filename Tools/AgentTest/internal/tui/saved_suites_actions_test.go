package tui

// Deleting (or discarding) a saved suite and creating its report.

import (
	"bytes"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"mosaic-agent-test/internal/report"
	"mosaic-agent-test/internal/savedsuite"
)

func TestSavedSuiteDelete_AsksFirst(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())

	s.press(t, keyDelete)

	s.assertScreen(t, ScreenSavedSuiteConfirm)
	s.assertShows(t, "beta-suite")
	if s.called("delete:") {
		t.Errorf("deleted before the user confirmed: %v", s.saved.calls)
	}
}

func TestSavedSuiteDelete_ConfirmingRemovesExactlyTheChosenSuite(t *testing.T) {
	// beta-suite is unfinished (discard), alpha-suite finished (delete).
	for _, name := range []string{"alpha-suite", "beta-suite"} {
		t.Run(name, func(t *testing.T) {
			s := newTestChosenList(t, newTestSavedSessions())
			s.choose(t, name)

			s.press(t, keyDelete, keyConfirm)

			s.assertScreen(t, ScreenSavedSuites)
			want := []string{"delete:saved-" + name}
			got := slices.DeleteFunc(slices.Clone(s.saved.calls), func(c string) bool { return c == "list" })
			if !slices.Equal(got, want) {
				t.Errorf("calls = %v, want %v", got, want)
			}
			view := safeView(t, s.model)
			if len(s.saved.saved) != 1 || listsSuite(view, name) || !listsSuite(view, s.saved.saved[0].SuiteID) {
				t.Errorf("view shall list only the remaining suite:\n%s", view)
			}

			// The cursor is on an entry again, also after deleting the last one.
			remaining := s.saved.saved[0].ID
			s.press(t, keyReport)
			if !s.called("report:" + remaining) {
				t.Errorf("calls = %v, want the report of %s", s.saved.calls, remaining)
			}
		})
	}
}

func TestSavedSuiteDelete_DamagedEntryCanBeDeleted(t *testing.T) {
	damaged := savedsuite.Summary{ID: "saved-delta-suite", Problem: "header is unreadable"}
	s := newTestOpenList(t, newTestSavedSessions(newTestSummary("alpha-suite", 3, 8), damaged))
	s.choose(t, damaged.ID)

	s.press(t, keyDelete, keyConfirm)

	s.assertScreen(t, ScreenSavedSuites)
	want := []string{"delete:" + damaged.ID}
	if got := callsWithout(s.saved.calls, "list"); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
	view := safeView(t, s.model)
	if strings.Contains(view, "header is unreadable") || !listsSuite(view, "alpha-suite") {
		t.Errorf("view shall list only the good suite:\n%s", view)
	}
}

func TestSavedSuiteDelete_DeletingTheOnlySuiteLeavesAnEmptyList(t *testing.T) {
	s := newTestOpenList(t, newTestSavedSessions(newTestSummary("alpha-suite", 3, 8)))
	s.press(t, keyDelete, keyConfirm)
	s.assertScreen(t, ScreenSavedSuites)

	s.press(t, keyContinue, keyReport, keyDelete)

	s.assertScreen(t, ScreenSavedSuites)
	want := []string{"delete:saved-alpha-suite"}
	if got := callsWithout(s.saved.calls, "list"); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
	if view := safeView(t, s.model); !regexp.MustCompile(`(?i)no saved suites`).MatchString(view) {
		t.Errorf("view does not say that there are no saved suites:\n%s", view)
	}
}

// listsSuite reports whether view has a list entry of the suite. A message
// that only names the suite is no entry.
func listsSuite(view, name string) bool {
	return slices.ContainsFunc(strings.Split(view, "\n"), func(line string) bool {
		return strings.Contains(line, name) && strings.Contains(line, "claude-code")
	})
}

func TestSavedSuiteDelete_CancellingChangesNothing(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())

	s.press(t, keyDelete, keyBack)

	s.assertScreen(t, ScreenSavedSuites)
	if s.called("delete:") {
		t.Errorf("cancelling deleted: %v", s.saved.calls)
	}
	s.assertShows(t, "alpha-suite", "beta-suite")
}

func TestSavedSuiteDelete_RunsInTheBackground(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())
	s.press(t, keyDelete)

	m, cmd := safeUpdate(t, s.model, keyConfirm)

	if s.called("delete:") {
		t.Fatal("deleted inside Update")
	}
	s.model = m
	s.drain(t, cmd, "")
	if !s.called("delete:saved-beta-suite") {
		t.Errorf("calls = %v, want the chosen suite deleted", s.saved.calls)
	}
}

func TestSavedSuiteDelete_FailureShowsTheCause(t *testing.T) {
	sessions := newTestSavedSessions()
	sessions.deleteErr = savedsuite.ErrInUse
	s := newTestChosenList(t, sessions)

	s.press(t, keyDelete, keyConfirm)

	s.assertScreen(t, ScreenSavedSuiteNotice)
	s.assertShows(t, savedsuite.ErrInUse.Error())
	s.press(t, keyBack)
	s.assertScreen(t, ScreenSavedSuites)
	s.assertShows(t, "beta-suite")
}

func TestSavedSuiteReport_IsWrittenAndItsPlaceShown(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())

	s.press(t, keyReport)

	s.assertScreen(t, ScreenSavedSuiteNotice)
	const path = "report-suites/beta-suite.yaml.json"
	s.assertShows(t, path)
	var want bytes.Buffer
	if err := report.RenderJSON(&want, report.Result{SuiteID: "beta-suite", SavedSuiteID: "saved-beta-suite"}); err != nil {
		t.Fatal(err)
	}
	if len(s.written) != 1 || !bytes.Equal(s.written[path], want.Bytes()) {
		t.Errorf("written = %q, want the report of the chosen suite at %s", s.written, path)
	}
	if s.called("continue:") || s.called("run:") || s.called("delete:") {
		t.Errorf("creating a report did more than that: %v", s.saved.calls)
	}
	s.press(t, keyBack)
	s.assertScreen(t, ScreenSavedSuites)
}

func TestSavedSuiteReport_IsCreatedInTheBackground(t *testing.T) {
	s := newTestChosenList(t, newTestSavedSessions())

	m, cmd := safeUpdate(t, s.model, keyReport)

	if s.called("report:") || len(s.written) != 0 {
		t.Fatalf("the report was created inside Update: %v", s.saved.calls)
	}
	s.model = m
	s.drain(t, cmd, "")
	if len(s.written) != 1 {
		t.Errorf("written = %v, want one report", s.written)
	}
}

func TestSavedSuiteReport_FailureShowsTheCause(t *testing.T) {
	for name, fail := range map[string]func(*savedScreen){
		"suite cannot be read": func(s *savedScreen) { s.saved.reportErr = errors.New("disk-is-full") },
		"file cannot be written": func(s *savedScreen) {
			s.model.opts.WriteFile = func(string, []byte) error { return errors.New("disk-is-full") }
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestChosenList(t, newTestSavedSessions())
			fail(s)

			s.press(t, keyReport)

			s.assertScreen(t, ScreenSavedSuiteNotice)
			s.assertShows(t, "disk-is-full")
			if len(s.written) != 0 {
				t.Errorf("written = %v, want nothing", s.written)
			}
		})
	}
}
