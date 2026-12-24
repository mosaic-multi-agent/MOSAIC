package interceptor_test

// The shell carries the artifact choice and the dispatch ID through to the
// reply and to the files on disk.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// encodePreWriting is a worker pre call that names an output artifact.
func encodePreWriting(t *testing.T, token, output string) []byte {
	t.Helper()
	id := workerIdentity("worker")
	b, err := json.Marshal(map[string]any{
		"phase": "pre", "tool": id.ToolName, "agent": id.AgentIdentity, "token": token,
		"task_description": "do work", "output_artifacts": []string{output},
	})
	if err != nil {
		t.Fatalf("encoding the pre call: %v", err)
	}
	return b
}

func TestDirectRoute_ArtifactCallCountSurvivesBetweenInterceptorRuns(t *testing.T) {
	stub := func(area string, invocation int, response string) domain.Stub {
		s := shellStub("worker", invocation, response)
		s.Match.Artifact = domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{area + "/Plan.md"}}
		return s
	}
	h := newDirectHarness(t, baseState(), shellRegistry(
		stub("Billing", 1, `"billing-1"`),
		stub("Billing", 2, `"billing-2"`),
		stub("Catalog", 1, `"catalog-1"`),
	))

	for _, call := range [][2]string{{"a", "Billing"}, {"b", "Catalog"}, {"c", "Billing"}} {
		runInto(h.Config, domain.PhasePre, encodePreWriting(t, call[0], call[1]+"/Plan.md"), &hookWriter{})
	}

	for token, want := range map[string]string{"a": `"billing-1"`, "b": `"catalog-1"`, "c": `"billing-2"`} {
		if released := releaseCall(t, h.Config, token); released.Reply != want {
			t.Errorf("reply %s = %s (%s), want %s", token, released.Reply, released.Kind, want)
		}
	}
}

func TestDirectRoute_DispatchIDIsReplacedInTheReplyAndInCreatedFiles(t *testing.T) {
	stub := shellStub("worker", 1, `{"agent_instance_id":"{agent_instance_id}"}`)
	stub.SideEffects = []domain.FileEffect{{Path: "out/notes.md", Content: "by {agent_instance_id} in {run_id}"}}
	h := newDirectHarness(t, baseState(), shellRegistry(stub))
	h.Config.RunID = "run-42"

	runInto(h.Config, domain.PhasePre,
		encodePre(t, workerIdentity("worker"), "a", "worker#3", "do work"), &hookWriter{})
	released := releaseCall(t, h.Config, "a")

	if want := `{"agent_instance_id":"worker#3"}`; released.Reply != want {
		t.Errorf("reply = %s (%s), want %s", released.Reply, released.Kind, want)
	}
	data, err := os.ReadFile(filepath.Join(h.SubjectDir, "out", "notes.md"))
	if err != nil {
		t.Fatalf("reading the created file: %v", err)
	}
	if want := "by worker#3 in run-42"; string(data) != want {
		t.Errorf("file = %q, want %q", data, want)
	}
}
