package resultstore

import (
	"fmt"
	"strings"
)

// storeReport files one report and records the outcome in result. It returns
// an error only for infrastructure failures.
func storeReport(fs FileSystem, root, srcPath string, result *StoreResult) error {
	data, err := fs.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("reading report file %q: %w", srcPath, err)
	}

	// Checked before anything else about the content.
	if reason := partialReason(data); reason != "" {
		result.SkippedPartial++
		result.skip(srcPath, SkipPartial, reason)
		return nil
	}

	parsed, parseErr := ParseAndValidate(data)
	if parseErr != nil {
		result.SkippedNonReport++
		result.skip(srcPath, SkipNotReport, parseErr.Error())
		return nil
	}
	if reason := unverifiedModelReason(parsed.Raw); reason != "" {
		result.SkippedUnverifiedModel++
		result.skip(srcPath, SkipUnverifiedModel, reason)
		return nil
	}
	if parsed.SubjectVersion == unknownValue {
		result.SkippedUnknown++
		result.skip(srcPath, SkipUnknownVersion, "unknown version")
		return nil
	}

	return fileReport(fs, root, srcPath, data, parsed, result)
}

// fileReport copies a validated report into the results tree, replacing the
// stored earlier reports of the same saved suite.
func fileReport(fs FileSystem, root, srcPath string, data []byte, parsed ParsedReport, result *StoreResult) error {
	// {root}/Orchestrator/{version}/{suite}--{harness}--{model-short}--{timestamp}.json
	filename := fmt.Sprintf("%s--%s--%s--%s.json", parsed.SuiteID, parsed.HarnessID, parsed.ModelShort,
		parsed.Timestamp.UTC().Format("20060102T150405"))
	versionDir := root + "/Orchestrator/" + parsed.SubjectVersion
	targetPath := versionDir + "/" + filename

	earlier, err := findSavedSuiteReports(fs, root, parsed.Raw.SavedSuiteID)
	if err != nil {
		return err
	}

	targetIsEarlier := false
	for _, stored := range earlier {
		if string(stored.data) == string(data) {
			result.skipDuplicate(srcPath, stored.path)
			return nil
		}
		targetIsEarlier = targetIsEarlier || stored.path == targetPath
	}
	for _, stored := range earlier {
		if parsed.Raw.FinishedAt.Before(stored.finishedAt) {
			result.SkippedOutdated++
			result.skip(srcPath, SkipOutdated,
				fmt.Sprintf("a newer report of the same saved suite is stored: %s", stored.path))
			return nil
		}
	}
	// A file of another saved suite, or of none, is never overwritten.
	if _, statErr := fs.Stat(targetPath); statErr == nil && !targetIsEarlier {
		result.skipDuplicate(srcPath, targetPath)
		return nil
	}

	if err := fs.MkdirAll(versionDir); err != nil {
		return fmt.Errorf("creating directory %q: %w", versionDir, err)
	}
	if err := writeReport(fs, targetPath, data); err != nil {
		return err
	}
	replaced, err := removeReplaced(fs, targetPath, targetIsEarlier, earlier)
	if err != nil {
		return err
	}

	result.Stored++
	result.Replaced += len(replaced)
	result.Reports = append(result.Reports, StoredReport{
		SourcePath:    srcPath,
		TargetPath:    targetPath,
		SkipReason:    SkipNone,
		ReplacedPaths: replaced,
	})
	return nil
}

// writeReport writes a report under a temporary name first, so that neither an
// incomplete report nor a half-overwritten one is ever read by summaries.
func writeReport(fs FileSystem, targetPath string, data []byte) error {
	tempPath := strings.TrimSuffix(targetPath, ".json") + ".tmp"
	err := fs.WriteFile(tempPath, data)
	if err == nil {
		err = fs.Rename(tempPath, targetPath)
	}
	if err != nil {
		_ = fs.Remove(tempPath) // best effort; the write error is what matters
		return fmt.Errorf("writing report to %q: %w", targetPath, err)
	}
	return nil
}

// skip records a report that was not filed.
func (r *StoreResult) skip(srcPath string, reason SkipReason, message string) {
	r.Reports = append(r.Reports, StoredReport{
		SourcePath: srcPath,
		Skipped:    true,
		SkipReason: reason,
		Message:    message,
	})
}

func (r *StoreResult) skipDuplicate(srcPath, storedPath string) {
	r.SkippedDuplicate++
	r.skip(srcPath, SkipDuplicate, fmt.Sprintf("duplicate of %s", storedPath))
}
