package savedsuite

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"mosaic-agent-test/internal/domain"
)

const (
	stdoutName  = "stdout.txt"
	stderrName  = "stderr.txt"
	runFileName = "run.json"
	stagingName = "staging"
	maxNamePart = 40
)

// runInfo is the content of run.json.
type runInfo struct {
	Test       string               `json:"test"`
	Repetition int                  `json:"repetition"`
	RunID      string               `json:"run_id"`
	Kind       domain.RunOutputKind `json:"kind"`
	ExitCode   int                  `json:"exit_code"`
	Message    string               `json:"message"`
	EndedAt    time.Time            `json:"ended_at"`
}

var (
	plainName  = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9._-]{0,80}[A-Za-z0-9_-])?$`)
	deviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$`)
	unsafeRune = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

// hashedName is a folder name that differs for different values, also on file
// systems that ignore letter case.
func hashedName(value string) string {
	readable := unsafeRune.ReplaceAllString(value, "_")
	readable = readable[:min(len(readable), maxNamePart)]
	sum := sha256.Sum256([]byte(value))
	return readable + "-" + hex.EncodeToString(sum[:8])
}

func runFolderName(runID string) string {
	if plainName.MatchString(runID) && !deviceName.MatchString(runID) {
		return runID
	}
	return hashedName(runID)
}

// writeOutput puts the files of one run into a staging folder and moves it into
// place, so that readers only see complete runs.
func writeOutput(suiteDir string, o domain.RunOutput) (err error) {
	meta, err := marshal(runInfo{
		Test: o.Key.TestName, Repetition: o.Key.RunNumber, RunID: o.Key.RunID,
		Kind: o.Kind, ExitCode: o.ExitCode, Message: o.Message, EndedAt: o.EndedAt,
	})
	if err != nil {
		return err
	}
	staging := filepath.Join(suiteDir, stagingName)
	if err := removeAll(staging); err != nil {
		return err
	}
	if err := os.MkdirAll(staging, 0o700); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeAll(staging)) }()

	for name, data := range map[string][]byte{
		stdoutName: []byte(o.Stdout), stderrName: []byte(o.Stderr), runFileName: meta,
	} {
		if err := writeNewFile(filepath.Join(staging, name), data); err != nil {
			return err
		}
	}
	parent := filepath.Join(suiteDir, outputDirName, hashedName(o.Key.TestName), "rep-"+strconv.Itoa(o.Key.RunNumber))
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	target := filepath.Join(parent, runFolderName(o.Key.RunID))
	if _, err := os.Lstat(target); err == nil {
		return fmt.Errorf("output of run %q is already saved", o.Key.RunID)
	}
	return rename(staging, target)
}

func readOutput(dir string) (domain.RunOutput, error) {
	var files [3][]byte
	for i, name := range []string{runFileName, stdoutName, stderrName} {
		data, err := readFile(filepath.Join(dir, name))
		if err != nil {
			return domain.RunOutput{}, err
		}
		files[i] = data
	}
	info, err := unmarshal[runInfo](files[0])
	if err != nil {
		return domain.RunOutput{}, err
	}
	return domain.RunOutput{
		Key:  domain.RunKey{RunID: info.RunID, TestName: info.Test, RunNumber: info.Repetition},
		Kind: info.Kind, ExitCode: info.ExitCode, Message: info.Message, EndedAt: info.EndedAt,
		Stdout: string(files[1]), Stderr: string(files[2]),
	}, nil
}

// readOutputs returns every kept output below suiteDir, oldest first.
func readOutputs(suiteDir string) ([]domain.RunOutput, error) {
	outputs := []domain.RunOutput{}
	root := filepath.Join(suiteDir, outputDirName)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) && path == root {
			return fs.SkipAll
		}
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() != runFileName {
			return nil
		}
		o, err := readOutput(filepath.Dir(path))
		if err != nil {
			return err
		}
		outputs = append(outputs, o)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrDamaged, strings.TrimSpace(err.Error()))
	}
	slices.SortStableFunc(outputs, func(a, b domain.RunOutput) int { return a.EndedAt.Compare(b.EndedAt) })
	return outputs, nil
}
