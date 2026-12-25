package runner

// Faults only the harness plugin can see, taken from its fault files into the
// evidence. They count for every adapter and however the run ended.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

// harnessFault is the content of one fault file. Token is the correlation token
// of the dispatch, empty when the plugin could not learn it.
type harnessFault struct {
	Token string `json:"token"`
	Cause string `json:"cause"`
	// GaveUpWaiting is set when the harness ended the call that was waiting
	// for a held reply.
	GaveUpWaiting bool `json:"gave_up_waiting"`
}

// recordHarnessFaults records faults the plugin of the run left behind. It
// returns the subject result of the snapshot, marked as a failure of the tool
// when there is a fault. A subject that never started stays a spawn failure.
func recordHarnessFaults(
	d Deps, req Request, sb domain.Sandbox, faults []harnessFault, snap *Snapshot,
) domain.SubjectResult {
	if len(faults) == 0 {
		return snap.SubjectResult
	}

	seqs := dispatchSeqs(d, sb)
	for _, f := range faults {
		snap.Records = append(snap.Records, domain.LogRecord{
			Kind:             domain.RecordRun,
			Event:            domain.RunEventInfrastructureFault,
			TestID:           req.Test.Definition.Name,
			RunNumber:        req.Key.RunNumber,
			Timestamp:        d.Clock.Now(),
			Seq:              seqs[f.Token],
			CorrelationToken: f.Token,
			Detail:           f.Cause,
		})
	}
	if !snap.SubjectResult.FailedStart() {
		snap.SubjectResult.Disposition = domain.DispositionInfrastructureStop
	}
	return snap.SubjectResult
}

// readHarnessFaults returns one fault per entry of the fault folder. A folder
// or file that cannot be read is returned as a fault of its own.
func readHarnessFaults(sb domain.Sandbox) []harnessFault {
	dir := sb.HarnessFaultsDir()
	// Looked at first because listing something that is not a folder is
	// reported as "does not exist" on some platforms.
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	entries, err := os.ReadDir(dir)
	var faults []harnessFault
	if err != nil {
		faults = append(faults, harnessFault{Cause: fmt.Sprintf(
			"the fault folder %s could not be listed: %v", domain.HarnessFaultsDirName, err)})
	}
	// A failed listing may still have returned some entries.
	for _, e := range entries {
		fault, err := readHarnessFault(filepath.Join(dir, e.Name()))
		if err != nil {
			fault = harnessFault{Cause: fmt.Sprintf(
				"the fault file %s could not be read: %v", e.Name(), err)}
		}
		faults = append(faults, fault)
	}
	return faults
}

func readHarnessFault(path string) (harnessFault, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return harnessFault{}, err
	}
	var fault harnessFault
	if err := json.Unmarshal(data, &fault); err != nil {
		return harnessFault{}, err
	}
	if fault.Cause == "" {
		return harnessFault{}, errors.New("it names no cause")
	}
	return fault, nil
}

// dispatchSeqs maps the correlation tokens in run state to dispatch numbers.
// Unreadable run state leaves every number unknown; it is reported as residue.
func dispatchSeqs(d Deps, sb domain.Sandbox) map[string]int {
	state, err := runstate.NewStore(sb.ControlDir, d.Clock).Read()
	if err != nil {
		return nil
	}
	seqs := make(map[string]int, len(state.Dispatches))
	for _, t := range state.Dispatches {
		if t.CorrelationToken != "" {
			seqs[t.CorrelationToken] = t.Seq
		}
	}
	return seqs
}
