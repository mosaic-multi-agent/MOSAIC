package tui

// The rules of the named groups of runs, apart from any screen.

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// assertGroups checks names, order of creation and members of all groups.
func assertGroups(t *testing.T, g RunGroups, want ...domain.RunGroup) {
	t.Helper()
	got := g.All()
	same := slices.EqualFunc(got, want, func(a, b domain.RunGroup) bool {
		return a.Name == b.Name && slices.Equal(a.RunIDs, b.RunIDs)
	})
	if !same {
		t.Errorf("groups = %+v, want %+v", got, want)
	}
}

func group(name string, ids ...string) domain.RunGroup {
	return domain.RunGroup{Name: name, RunIDs: ids}
}

// groupsWith creates the given groups and fails the test when one is refused.
func groupsWith(t *testing.T, want ...domain.RunGroup) RunGroups {
	t.Helper()
	var g RunGroups
	for _, w := range want {
		if err := g.Create(w.Name, w.RunIDs); err != nil {
			t.Fatalf("setup: Create(%q) = %v", w.Name, err)
		}
	}
	return g
}

func TestRunGroups_TheZeroValueHasNoGroups(t *testing.T) {
	var g RunGroups

	assertGroups(t, g)
}

func TestRunGroups_CreateKeepsOrderOfCreationAndSortsMembers(t *testing.T) {
	g := groupsWith(t, group("zulu", "run-c", "run-a", "run-b"), group("alpha", "run-b"))

	assertGroups(t, g, group("zulu", "run-a", "run-b", "run-c"), group("alpha", "run-b"))
}

func TestRunGroups_CreateNormalisesTheName(t *testing.T) {
	g := groupsWith(t, group("  SCL \n baseline\t", "run-a"))

	assertGroups(t, g, group("SCL baseline", "run-a"))
}

func TestRunGroups_CreateRefusesAndChangesNothing(t *testing.T) {
	cases := []struct {
		name  string
		group string
		ids   []string
		want  error
	}{
		{"blank name", "", []string{"run-b"}, screens.ErrGroupNameBlank},
		{"white space only", " \t\n ", []string{"run-b"}, screens.ErrGroupNameBlank},
		{"used name", "SCL", []string{"run-b"}, screens.ErrGroupNameUsed},
		{"used name with surrounding space", "  SCL ", []string{"run-b"}, screens.ErrGroupNameUsed},
		{"no runs", "other", nil, screens.ErrNoRunsSelected},
		{"empty run list", "other", []string{}, screens.ErrNoRunsSelected},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := groupsWith(t, group("SCL", "run-a"))

			err := g.Create(c.group, c.ids)

			if !errors.Is(err, c.want) {
				t.Errorf("Create = %v, want %v", err, c.want)
			}
			assertGroups(t, g, group("SCL", "run-a"))
		})
	}
}

func TestRunGroups_NamesAreCaseSensitive(t *testing.T) {
	g := groupsWith(t, group("SCL", "run-a"), group("scl", "run-b"))

	assertGroups(t, g, group("SCL", "run-a"), group("scl", "run-b"))
}

func TestRunGroups_ARunCanBeInAnyNumberOfGroups(t *testing.T) {
	var g RunGroups
	const count = 50
	var want []domain.RunGroup

	for i := range count {
		name := fmt.Sprintf("group-%02d", i)
		if err := g.Create(name, []string{"run-a"}); err != nil {
			t.Fatalf("Create(%q) = %v", name, err)
		}
		want = append(want, group(name, "run-a"))
	}

	assertGroups(t, g, want...)
}

func TestRunGroups_AddMergesMembersAndIgnoresRepeats(t *testing.T) {
	g := groupsWith(t, group("SCL", "run-b"), group("KPA", "run-z"))

	if err := g.Add("SCL", []string{"run-c", "run-b", "run-a"}); err != nil {
		t.Fatalf("Add = %v", err)
	}

	assertGroups(t, g, group("SCL", "run-a", "run-b", "run-c"), group("KPA", "run-z"))
}

func TestRunGroups_AddOfNoRunsIsRefused(t *testing.T) {
	g := groupsWith(t, group("SCL", "run-a"))

	err := g.Add("SCL", nil)

	if !errors.Is(err, screens.ErrNoRunsSelected) {
		t.Errorf("Add = %v, want %v", err, screens.ErrNoRunsSelected)
	}
	assertGroups(t, g, group("SCL", "run-a"))
}

func TestRunGroups_RemoveTakesOneMemberFromOneGroupOnly(t *testing.T) {
	g := groupsWith(t, group("SCL", "run-a", "run-b"), group("KPA", "run-a"))

	g.Remove("SCL", "run-a")

	assertGroups(t, g, group("SCL", "run-b"), group("KPA", "run-a"))
}

func TestRunGroups_AGroupLeftWithoutMembersStaysAndCanBeFilledAgain(t *testing.T) {
	g := groupsWith(t, group("SCL", "run-a"))

	g.Remove("SCL", "run-a")
	assertGroups(t, g, group("SCL"))

	if err := g.Add("SCL", []string{"run-b"}); err != nil {
		t.Fatalf("Add = %v", err)
	}
	assertGroups(t, g, group("SCL", "run-b"))
}

func TestRunGroups_RenameKeepsPositionAndMembers(t *testing.T) {
	g := groupsWith(t, group("one", "run-a"), group("two", "run-b"), group("three", "run-c"))

	if err := g.Rename("two", "  second \n group "); err != nil {
		t.Fatalf("Rename = %v", err)
	}

	assertGroups(t, g, group("one", "run-a"), group("second group", "run-b"), group("three", "run-c"))
}

func TestRunGroups_RenameToItsOwnNameIsAllowed(t *testing.T) {
	g := groupsWith(t, group("one", "run-a"), group("two", "run-b"))

	if err := g.Rename("one", "one"); err != nil {
		t.Errorf("Rename = %v, want nil", err)
	}

	assertGroups(t, g, group("one", "run-a"), group("two", "run-b"))
}

func TestRunGroups_RenameRefusesAndChangesNothing(t *testing.T) {
	cases := []struct {
		name, to string
		want     error
	}{
		{"blank", "   ", screens.ErrGroupNameBlank},
		{"used by another group", "two", screens.ErrGroupNameUsed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := groupsWith(t, group("one", "run-a"), group("two", "run-b"))

			err := g.Rename("one", c.to)

			if !errors.Is(err, c.want) {
				t.Errorf("Rename = %v, want %v", err, c.want)
			}
			assertGroups(t, g, group("one", "run-a"), group("two", "run-b"))
		})
	}
}

func TestRunGroups_DeleteRemovesTheGroupAndFreesItsName(t *testing.T) {
	g := groupsWith(t, group("one", "run-a"), group("two", "run-b"))

	g.Delete("one")
	assertGroups(t, g, group("two", "run-b"))

	if err := g.Create("one", []string{"run-c"}); err != nil {
		t.Fatalf("Create after Delete = %v", err)
	}
	assertGroups(t, g, group("two", "run-b"), group("one", "run-c"))
}

func TestRunGroups_AnUnknownGroupNameHasNoEffect(t *testing.T) {
	g := groupsWith(t, group("SCL", "run-a"))

	// Whether these report an error is not specified; only the effect is.
	_ = g.Add("absent", []string{"run-b"})
	_ = g.Rename("absent", "other")
	g.Remove("absent", "run-a")
	g.Delete("absent")
	g.Remove("SCL", "run-unknown")

	assertGroups(t, g, group("SCL", "run-a"))
}

func TestRunGroups_AllReturnsACopy(t *testing.T) {
	g := groupsWith(t, group("SCL", "run-a", "run-b"))

	all := g.All()
	all[0].Name = "changed"
	all[0].RunIDs[0] = "run-changed"

	assertGroups(t, g, group("SCL", "run-a", "run-b"))
}

func TestRunGroups_TheCallersRunListIsNotShared(t *testing.T) {
	ids := []string{"run-b", "run-a"}
	g := groupsWith(t, group("SCL", ids...))

	ids[0], ids[1] = "run-x", "run-y"

	assertGroups(t, g, group("SCL", "run-a", "run-b"))
}
