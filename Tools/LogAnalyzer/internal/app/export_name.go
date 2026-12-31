package app

// Display names entered while the tool is open: remembering them in a session
// and applying them to an aggregate.

import (
	"maps"
	"slices"

	"mosaic-log-analyzer/internal/domain"
)

// EnteredNames returns a copy of the names entered so far, by run ID. An entry with
// an empty name is an entered removal. nil when nothing was entered.
func (s *Session) EnteredNames() domain.RunNames {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return maps.Clone(s.entered)
}

// recordName remembers the name entered for a run. The aggregate is replaced,
// never altered, so what was handed out earlier stays as it was.
func (s *Session) recordName(runID, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entered := maps.Clone(s.entered)
	if entered == nil {
		entered = domain.RunNames{}
	}
	entered[runID] = name
	s.entered = entered
	s.aggregate = withNames(s.aggregate, domain.RunNames{runID: name})
}

// normalizedNames returns a normalised copy of names, nil when there are none.
func normalizedNames(names domain.RunNames) domain.RunNames {
	if len(names) == 0 {
		return nil
	}
	out := make(domain.RunNames, len(names))
	for id, name := range names {
		out[id] = domain.NormalizeDisplayName(name)
	}
	return out
}

// withNames returns agg with the given names applied to the runs it holds; an
// empty name removes the run's name. The runs of agg itself are not altered.
func withNames(agg domain.Aggregate, names domain.RunNames) domain.Aggregate {
	if len(names) == 0 {
		return agg
	}
	agg.Runs = slices.Clone(agg.Runs)
	for i := range agg.Runs {
		if name, ok := names[agg.Runs[i].Run.ID]; ok {
			agg.Runs[i].DisplayName = name
		}
	}
	return agg
}
