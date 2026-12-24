package runner

// Directly delivered replies: protocol violations are counted from them, and
// the registry written for the interceptor keeps a reply's bytes.

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/protocolcheck"
	"mosaic-agent-test/internal/interceptor"
)

const violatingReply = `{"status_code":"NOT_A_STATUS"}`

// unrequestedDataReply violates the protocol only in the light of its request,
// which asked for no result summary.
const unrequestedDataReply = `{"agent_instance_id":"worker#1","run_id":"r","status_code":"SUCCESS",` +
	`"status_message":"done","result_data":"summary"}`

func violationRecords(end domain.LogRecord) []domain.LogRecord {
	end.Kind, end.Seq = domain.RecordEnd, 1
	return []domain.LogRecord{
		{Kind: domain.RecordStart, Seq: 1, Message: &domain.TaskMessage{AgentInstanceID: "worker#1", RunID: "r"}},
		end,
	}
}

func TestProtocolViolations_DeliveredReplyIsCounted(t *testing.T) {
	reply := unrequestedDataReply

	got := collaboratorProtocolViolations(violationRecords(domain.LogRecord{
		Finish: domain.FinishDelivered, Reply: &reply,
	}))

	class := domain.ViolationClassKey(protocolcheck.ViolationUnrequestedResultData)
	if want := map[domain.ViolationClassKey]int{class: 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("violations = %v, want %v", got, want)
	}
}

func TestProtocolViolations_HarnessFailedDispatchContributesNone(t *testing.T) {
	got := collaboratorProtocolViolations(violationRecords(domain.LogRecord{
		Finish: domain.FinishHarnessFailed,
	}))

	if len(got) != 0 {
		t.Errorf("violations = %v, want none", got)
	}
}

func TestControlDocument_RegistryKeepsTheReplyBytes(t *testing.T) {
	authored := "{ \"status_code\" : \"SUCCESS\",\n\t\"note\": \"<a&b>\" }"
	dir := t.TempDir()
	reg := domain.StubRegistry{
		SchemaVersion:   1,
		OnUnmatched:     domain.UnmatchedGenericResponse,
		GenericResponse: json.RawMessage(authored),
		Stubs: []domain.Stub{{
			Match:    domain.StubMatch{Identity: domain.CollaboratorIdentity{ToolName: "Task", AgentIdentity: "w"}, Invocation: 1},
			Response: json.RawMessage(authored),
		}},
	}

	if err := writeControlDocument(filepath.Join(dir, domain.ActiveRegistryFileName), reg); err != nil {
		t.Fatalf("writeControlDocument: %v", err)
	}
	loaded, err := interceptor.LoadRegistry(dir)
	if err != nil {
		t.Fatalf("LoadRegistry: %v", err)
	}

	if len(loaded.Stubs) != 1 || string(loaded.Stubs[0].Response) != authored {
		t.Errorf("stub response = %q, want %q", loaded.Stubs[0].Response, authored)
	}
	if string(loaded.GenericResponse) != authored {
		t.Errorf("generic response = %q, want %q", loaded.GenericResponse, authored)
	}
}
