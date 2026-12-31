package tui

import (
	"slices"

	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/tui/screens"
)

// RunGroups holds the named groups in memory, in order of creation. The zero
// value is empty.
type RunGroups struct {
	list []domain.RunGroup
}

// All returns a copy of the groups; members are ascending by run ID.
func (g RunGroups) All() []domain.RunGroup {
	out := make([]domain.RunGroup, len(g.list))
	for i, group := range g.list {
		out[i] = domain.RunGroup{Name: group.Name, RunIDs: slices.Clone(group.RunIDs)}
	}
	return out
}

// Create adds a group of the given runs. It refuses with
// screens.ErrNoRunsSelected, screens.ErrGroupNameBlank or
// screens.ErrGroupNameUsed.
func (g *RunGroups) Create(name string, runIDs []string) error {
	if len(runIDs) == 0 {
		return screens.ErrNoRunsSelected
	}
	name = domain.NormalizeDisplayName(name)
	if name == "" {
		return screens.ErrGroupNameBlank
	}
	if g.index(name) >= 0 {
		return screens.ErrGroupNameUsed
	}
	g.list = append(g.list, domain.RunGroup{Name: name, RunIDs: memberSet(runIDs)})
	return nil
}

// Rename renames a group. It refuses with screens.ErrGroupNameBlank or
// screens.ErrGroupNameUsed.
func (g *RunGroups) Rename(name, newName string) error {
	i := g.index(name)
	if i < 0 {
		return nil
	}
	newName = domain.NormalizeDisplayName(newName)
	if newName == "" {
		return screens.ErrGroupNameBlank
	}
	if other := g.index(newName); other >= 0 && other != i {
		return screens.ErrGroupNameUsed
	}
	g.list[i].Name = newName
	return nil
}

// Add adds runs to a group. It refuses with screens.ErrNoRunsSelected.
func (g *RunGroups) Add(name string, runIDs []string) error {
	if len(runIDs) == 0 {
		return screens.ErrNoRunsSelected
	}
	if i := g.index(name); i >= 0 {
		g.list[i].RunIDs = memberSet(append(slices.Clone(g.list[i].RunIDs), runIDs...))
	}
	return nil
}

// Remove removes one run from a group.
func (g *RunGroups) Remove(name, runID string) {
	if i := g.index(name); i >= 0 {
		g.list[i].RunIDs = slices.DeleteFunc(slices.Clone(g.list[i].RunIDs),
			func(id string) bool { return id == runID })
	}
}

// Delete removes a group.
func (g *RunGroups) Delete(name string) {
	if i := g.index(name); i >= 0 {
		g.list = slices.Delete(slices.Clone(g.list), i, i+1)
	}
}

// index is the position of the group with exactly this name, or -1.
func (g RunGroups) index(name string) int {
	return slices.IndexFunc(g.list, func(group domain.RunGroup) bool { return group.Name == name })
}

// memberSet is runIDs ascending and without repeats, in a new slice.
func memberSet(runIDs []string) []string {
	ids := slices.Clone(runIDs)
	slices.Sort(ids)
	return slices.Compact(ids)
}
