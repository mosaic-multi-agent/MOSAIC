package resultstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// savedReport is a stored report of a saved suite.
type savedReport struct {
	path       string
	data       []byte
	finishedAt time.Time
}

// findSavedSuiteReports returns the stored reports of the saved suite id from
// every version folder. An empty id matches nothing. Anything that cannot be
// listed or read is an error, since it could hide an earlier report.
func findSavedSuiteReports(fs FileSystem, root, id string) ([]savedReport, error) {
	if id == "" {
		return nil, nil
	}
	orchestratorRoot := root + "/Orchestrator"
	versions, err := listIfExists(fs, orchestratorRoot)
	if err != nil {
		return nil, err
	}

	var found []savedReport
	for _, version := range versions {
		versionDir := orchestratorRoot + "/" + version
		info, err := fs.Stat(versionDir)
		if errors.Is(err, os.ErrNotExist) || (err == nil && !info.IsDir) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("inspecting %q: %w", versionDir, err)
		}
		reports, err := savedSuiteReportsIn(fs, versionDir, id)
		if err != nil {
			return nil, err
		}
		found = append(found, reports...)
	}
	return found, nil
}

func savedSuiteReportsIn(fs FileSystem, dir, id string) ([]savedReport, error) {
	names, err := listIfExists(fs, dir)
	if err != nil {
		return nil, err
	}
	var found []savedReport
	for _, name := range names {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		path := dir + "/" + name
		data, err := fs.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading stored report %q: %w", path, err)
		}
		var head struct {
			SavedSuiteID string    `json:"saved_suite_id"`
			FinishedAt   time.Time `json:"finished_at"`
		}
		// A file that is no report belongs to no saved suite.
		if json.Unmarshal(data, &head) != nil || head.SavedSuiteID != id {
			continue
		}
		found = append(found, savedReport{path: path, data: data, finishedAt: head.FinishedAt})
	}
	return found, nil
}

func listIfExists(fs FileSystem, dir string) ([]string, error) {
	names, err := fs.ListDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("listing directory %q: %w", dir, err)
	}
	return names, nil
}

// removeReplaced removes the earlier reports after the new one is in place and
// returns the replaced paths, including targetPath when it held one of them.
// When nothing could be removed yet, a failure takes the new report away
// again, so that the stored state stays as it was.
func removeReplaced(fs FileSystem, targetPath string, targetIsEarlier bool, earlier []savedReport) ([]string, error) {
	var replaced []string
	if targetIsEarlier {
		replaced = append(replaced, targetPath)
	}
	for _, stored := range earlier {
		if stored.path == targetPath {
			continue
		}
		if err := fs.Remove(stored.path); err != nil {
			if len(replaced) == 0 {
				_ = fs.Remove(targetPath) // best effort; the removal error is what matters
			}
			return nil, fmt.Errorf("removing replaced report %q: %w", stored.path, err)
		}
		replaced = append(replaced, stored.path)
	}
	return replaced, nil
}
