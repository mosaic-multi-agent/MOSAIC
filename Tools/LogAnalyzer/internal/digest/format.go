package digest

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Version is the digest_version this package writes. MAJOR.MINOR.PATCH.
const Version = "1.7.0"

// formatName is the value of the top-level "format" key.
const formatName = "mosaic-run-digest"

var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// majorOf returns the major number of a MAJOR.MINOR.PATCH version.
func majorOf(version string) (int, bool) {
	if !versionPattern.MatchString(version) {
		return 0, false
	}
	major, err := strconv.Atoi(strings.SplitN(version, ".", 2)[0])
	return major, err == nil
}

// storesCompactionShape reports whether digests of this version record each
// compaction's span and shape (1.2.0 and later). Older digests hold one entry
// per logged event and are paired on load.
func storesCompactionShape(version string) bool {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return true
	}
	minor, err := strconv.Atoi(parts[1])
	return err != nil || minor >= 2
}

// Wire values of closed vocabularies.
const (
	stateOpen   = "open"
	stateClosed = "closed"

	pairingPaired    = "paired"
	pairingStartOnly = "start_only"
	pairingEndOnly   = "end_only"

	shapeSingle   = "single"
	shapePaired   = "paired"
	shapePreOnly  = "pre_only"
	shapePostOnly = "post_only"

	severityInfo    = "info"
	severityWarning = "warning"

	scopeRun            = "run"
	scopeUnattributable = "unattributable"
	scopeGeneral        = "general"

	actorOrchestrator  = "orchestrator"
	actorAgentInstance = "agent_instance"
)

// The types below are the digest file format. Only keys declared here are ever
// written; the encoder never marshals domain structs directly.

type digestDoc struct {
	Format         string       `json:"format"`
	DigestVersion  string       `json:"digest_version"`
	ToolVersion    string       `json:"tool_version,omitempty"`
	WrittenAt      string       `json:"written_at,omitempty"`
	Runs           []runDoc     `json:"runs"`
	Unattributable *runDoc      `json:"unattributable,omitempty"`
	Findings       []findingDoc `json:"findings,omitempty"`
}

type runDoc struct {
	RunID                string            `json:"run_id,omitempty"`
	DisplayName          optionalText      `json:"display_name,omitempty"` // named runs only
	Provisional          bool              `json:"provisional"`
	Harnesses            []string          `json:"harnesses,omitempty"`
	SchemaVersions       []string          `json:"schema_versions,omitempty"`
	AdapterVersion       string            `json:"adapter_version,omitempty"`
	OrchestratorModel    string            `json:"orchestrator_model,omitempty"`
	OrchestratorProvider string            `json:"orchestrator_provider,omitempty"`
	StartedAt            string            `json:"started_at,omitempty"`
	EndedAt              string            `json:"ended_at,omitempty"`
	Outcome              string            `json:"outcome,omitempty"`
	Sessions             []sessionDoc      `json:"sessions,omitempty"`
	Orchestrator         orchestratorDoc   `json:"orchestrator"`
	Agents               []agentDoc        `json:"agents,omitempty"`
	Unattributed         *unattributedDoc  `json:"unattributed,omitempty"`
	Invocations          []invocationDoc   `json:"invocations,omitempty"`
	Turns                []turnDoc         `json:"turns,omitempty"`
	Notifications        []notificationDoc `json:"notifications,omitempty"`
	Compactions          []compactionDoc   `json:"compactions,omitempty"`
}

// optionalText is a descriptive text value that never invalidates the file:
// anything that is not a JSON string reads as absent.
type optionalText string

// UnmarshalJSON implements json.Unmarshaler.
func (t *optionalText) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		s = ""
	}
	*t = optionalText(s)
	return nil
}

type sessionDoc struct {
	SessionID string `json:"session_id,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
	EndedAt   string `json:"ended_at,omitempty"`
	Resumed   *bool  `json:"resumed,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Model     string `json:"model,omitempty"`
	Provider  string `json:"provider,omitempty"`
}

type orchestratorDoc struct {
	Usage     []usageDoc    `json:"usage,omitempty"`
	ToolCalls []toolCallDoc `json:"tool_calls,omitempty"`
}

// unattributedDoc is the run-level usage no actor could be assigned to.
type unattributedDoc struct {
	Usage []usageDoc `json:"usage,omitempty"`
}

type agentDoc struct {
	InstanceID string     `json:"instance_id,omitempty"`
	AgentType  string     `json:"agent_type,omitempty"`
	Usage      []usageDoc `json:"usage,omitempty"`
}

type invocationDoc struct {
	InstanceID string        `json:"instance_id,omitempty"`
	AgentType  string        `json:"agent_type,omitempty"`
	State      string        `json:"state"`
	StatusCode string        `json:"status_code,omitempty"`
	Model      string        `json:"model,omitempty"`
	Provider   string        `json:"provider,omitempty"`
	StartedAt  string        `json:"started_at,omitempty"`
	EndedAt    string        `json:"ended_at,omitempty"`
	EndEvents  int           `json:"end_events"`
	ToolCalls  []toolCallDoc `json:"tool_calls,omitempty"`

	StatusReasonCodes    json.RawMessage `json:"status_reason_codes,omitempty"`    // key omitted when unknown or open
	MalformedReasonCodes json.RawMessage `json:"malformed_reason_codes,omitempty"` // number only; key omitted when 0
}

type usageDoc struct {
	RecordID    string     `json:"record_id,omitempty"`
	At          string     `json:"at,omitempty"`
	Model       string     `json:"model,omitempty"`
	Provider    string     `json:"provider,omitempty"`
	Effort      string     `json:"effort,omitempty"`
	ServiceTier string     `json:"service_tier,omitempty"`
	Harness     string     `json:"harness,omitempty"`
	CallKind    string     `json:"call_kind,omitempty"` // non-main calls only
	CallLabel   string     `json:"call_label,omitempty"`
	SessionID   string     `json:"session_id,omitempty"`
	Tokens      *tokensDoc `json:"tokens,omitempty"`

	RequestedTools json.RawMessage `json:"requested_tools,omitempty"` // key omitted when not provided
}

type tokensDoc struct {
	Input           *int64 `json:"input_tokens,omitempty"`
	CacheRead       *int64 `json:"cache_read_tokens,omitempty"`
	CacheCreation   *int64 `json:"cache_creation_tokens,omitempty"`
	CacheCreation5m *int64 `json:"cache_creation_5m_tokens,omitempty"`
	CacheCreation1h *int64 `json:"cache_creation_1h_tokens,omitempty"`
	Output          *int64 `json:"output_tokens,omitempty"`
	Reasoning       *int64 `json:"reasoning_tokens,omitempty"`
}

type toolCallDoc struct {
	CallID    string `json:"call_id,omitempty"`
	ToolName  string `json:"tool_name,omitempty"`
	Status    string `json:"status,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
	EndedAt   string `json:"ended_at,omitempty"`
	Pairing   string `json:"pairing"`
}

type turnDoc struct {
	Actor *actorDoc `json:"actor"`
	Role  string    `json:"role,omitempty"`
	At    string    `json:"at,omitempty"`
}

type notificationDoc struct {
	Actor            *actorDoc `json:"actor"`
	At               string    `json:"at,omitempty"`
	NotificationType string    `json:"notification_type,omitempty"`
	RequiresResponse *bool     `json:"requires_response,omitempty"`
	Resolution       string    `json:"resolution,omitempty"`
	NotificationID   string    `json:"notification_id,omitempty"`
}

type compactionDoc struct {
	Actor        *actorDoc `json:"actor"`
	At           string    `json:"at,omitempty"`
	Trigger      string    `json:"trigger,omitempty"`
	TokensBefore *int64    `json:"tokens_before,omitempty"`
	TokensAfter  *int64    `json:"tokens_after,omitempty"`
	EndedAt      string    `json:"ended_at,omitempty"`
	Shape        string    `json:"shape,omitempty"`
}

type actorDoc struct {
	Kind       string `json:"kind"`
	InstanceID string `json:"instance_id,omitempty"`
	AgentType  string `json:"agent_type,omitempty"`
}

type findingDoc struct {
	Kind     string    `json:"kind"`
	Severity string    `json:"severity"`
	Scope    string    `json:"scope"`
	RunID    string    `json:"run_id,omitempty"`
	Actor    *actorDoc `json:"actor"`
}

// formatTime renders a time as RFC 3339 with nanoseconds, offset preserved;
// the zero time is absent ("").
func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339Nano)
}

// parseTime reads a formatted time; absent or unparseable text is the zero time.
func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
