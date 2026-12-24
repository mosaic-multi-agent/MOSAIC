// Package dispatches is the pure rule for describing, finding and naming the
// dispatches of a run. It imports only domain.
package dispatches

import (
	"slices"
	"sort"
	"strings"
	"time"

	"mosaic-agent-test/internal/domain"
)

// runFolderPrefix starts the name of a run's artifact folder; the run ID
// follows it.
const runFolderPrefix = "Orchestration-"

// Dispatch is one dispatch as seen by matching and ordering rules.
type Dispatch struct {
	Seq        int
	Identity   domain.CollaboratorIdentity
	Message    domain.TaskMessage
	Group      string
	StartedAt  time.Time
	Finished   bool
	FinishedAt time.Time // valid only when Finished
	Refused    bool
}

// Readable reports whether the message could be read well enough to match on:
// false when its extraction is degraded or failed.
func (d Dispatch) Readable() bool {
	return d.Message.Extraction != domain.ExtractionDegraded &&
		d.Message.Extraction != domain.ExtractionFailed
}

// FromRecords lists the numbered dispatches of a run in sequence order.
func FromRecords(records []domain.LogRecord) []Dispatch {
	// Start and end records are linked by token; the first end record counts.
	ended := map[string]time.Time{}
	for _, rec := range records {
		if rec.Kind != domain.RecordEnd || rec.CorrelationToken == "" {
			continue
		}
		if _, seen := ended[rec.CorrelationToken]; !seen {
			ended[rec.CorrelationToken] = rec.Timestamp
		}
	}

	var out []Dispatch
	for _, rec := range records {
		if rec.Kind != domain.RecordStart || rec.Seq <= 0 {
			continue
		}
		d := Dispatch{
			Seq:       rec.Seq,
			Identity:  rec.Identity,
			Group:     rec.Group,
			StartedAt: rec.Timestamp,
		}
		if rec.Message != nil {
			d.Message = *rec.Message
		} else {
			d.Message.Extraction = domain.ExtractionFailed
		}
		if rec.Outcome == domain.OutcomeHalt {
			d.Refused, d.Finished, d.FinishedAt = true, true, rec.Timestamp
		} else if at, ok := ended[rec.CorrelationToken]; ok {
			d.Finished, d.FinishedAt = true, at
		}
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// Fits reports whether d is of the selector's agent and carries its artifact.
// It ignores Match.
func Fits(sel domain.DispatchSelector, d Dispatch, runID string) bool {
	if d.Identity != sel.Identity || !d.Readable() {
		return false
	}

	var paths []string
	switch sel.Artifact.Direction {
	case domain.ArtifactInput:
		paths = d.Message.InputArtifacts
	case domain.ArtifactOutput:
		paths = d.Message.OutputArtifacts
	}

	for _, spelling := range sel.Artifact.Spellings {
		if slices.Contains(paths, spelling) {
			return true
		}
		if runID == "" {
			continue
		}
		// The one tolerated difference: the dispatch leaves out the run folder.
		short, ok := strings.CutPrefix(spelling, runFolderPrefix+runID+"/")
		if ok && slices.Contains(paths, short) {
			return true
		}
	}
	return false
}

// FindStatus is how a search for one dispatch ended.
type FindStatus string

const (
	Found     FindStatus = "found"
	None      FindStatus = "none"
	Ambiguous FindStatus = "ambiguous"
)

// FindResult is the outcome of Find.
type FindResult struct {
	Status   FindStatus
	Dispatch Dispatch   // valid only when Found
	Fitting  []Dispatch // every fitting dispatch, in sequence order
}

// Find applies Fits and Match to all, in sequence order.
func Find(sel domain.DispatchSelector, all []Dispatch, runID string) FindResult {
	res := FindResult{Status: None}
	for _, d := range all {
		if Fits(sel, d, runID) {
			res.Fitting = append(res.Fitting, d)
		}
	}
	sort.SliceStable(res.Fitting, func(i, j int) bool { return res.Fitting[i].Seq < res.Fitting[j].Seq })

	index := 0
	switch {
	case sel.Match > 0:
		index = sel.Match - 1
	case len(res.Fitting) > 1:
		res.Status = Ambiguous
		return res
	}
	if index < len(res.Fitting) {
		res.Status, res.Dispatch = Found, res.Fitting[index]
	}
	return res
}
