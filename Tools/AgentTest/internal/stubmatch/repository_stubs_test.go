package stubmatch_test

// Every stubs file kept in the tool's own tree still parses without errors, and
// for its stubs that name no artifact, choosing by call picks the same stub as
// choosing by agent and call number.

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/stubmatch"
)

func repositoryStubFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, root := range []string{"../../examples", "../../testdata", "../../tests"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".stubs.json") {
				files = append(files, path)
			}
			return err
		})
		if err != nil {
			t.Fatalf("walking %s: %v", root, err)
		}
	}
	if len(files) == 0 {
		t.Fatal("found no stubs files")
	}
	return files
}

// parseKeptStubFile parses one kept stubs file and fails on anything that would
// leave the selection check below with nothing, or only part of it, to compare.
func parseKeptStubFile(t *testing.T, path string) domain.StubRegistry {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	reg, report := authoring.ParseStubRegistry(authoring.Source{Path: path, Data: data})
	for _, d := range report.Diagnostics {
		if d.Severity == authoring.SeverityError {
			t.Errorf("%s: %s at %s: %s", path, d.Code, d.Pointer, d.Message)
		}
	}
	// Some kept files list no stubs on purpose, so the expected number is the
	// number the file itself lists.
	var written struct {
		Stubs []json.RawMessage `json:"stubs"`
	}
	if err := json.Unmarshal(data, &written); err != nil {
		t.Fatalf("decoding %s: %v", path, err)
	}
	if len(reg.Stubs) != len(written.Stubs) {
		t.Errorf("%s: parsed %d stubs, the file lists %d", path, len(reg.Stubs), len(written.Stubs))
	}
	return reg
}

func TestRepositoryStubFiles_SelectTheSameStubsByCallAsBefore(t *testing.T) {
	for _, path := range repositoryStubFiles(t) {
		reg := parseKeptStubFile(t, path)

		for _, stub := range reg.Stubs {
			id, n := stub.Match.Identity, stub.Match.Invocation
			call := stubmatch.Call{
				Dispatch: dispatches.Dispatch{
					Seq:      n,
					Identity: id,
					Message:  domain.TaskMessage{Extraction: domain.ExtractionParsed},
				},
				Ordinal: n,
			}

			before, after := stubmatch.Match(reg, id, n), stubmatch.MatchCall(reg, call)

			if !stub.Match.Artifact.IsZero() {
				continue
			}
			if !after.Matched || string(after.Stub.Response) != string(before.Stub.Response) {
				t.Errorf("%s: %s call %d chose %s, want %s",
					path, id.AgentIdentity, n, after.Stub.Response, before.Stub.Response)
			}
		}
	}
}
