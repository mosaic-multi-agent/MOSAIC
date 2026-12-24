// Package contract is the reusable adapter conformance suite for
// domain.HarnessAdapter. It is written once and driven against an adapter
// supplied through Config — never copied per adapter — so this suite is the
// executable specification of the port: any obligation an adapter must meet
// is asserted here, and any port method this suite cannot exercise is
// either unnecessary or under-specified.
//
// Every implementation of domain.HarnessAdapter, including the scripted
// internal/harness/fake adapter, is required to pass Run unchanged.
package contract

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// Config is what an adapter package supplies to run the suite against
// itself.
type Config struct {
	// Name identifies the adapter in test output.
	Name string

	// New constructs a fresh adapter bound to a fresh sandbox under dir.
	// Called once per subtest so no state leaks between obligations.
	New func(t *testing.T, dir string) domain.HarnessAdapter

	// NativePre synthesises the native payload of a pre-invocation call for a
	// given collaborator identity and correlation token, in the adapter's own
	// wire shape. This and the other Native seams are the only places a test
	// may speak the harness's native language.
	NativePre func(id domain.CollaboratorIdentity, msg domain.TaskMessage, token string) []byte

	// Observe interprets what the adapter emitted back to its harness and
	// reports the effect actually achieved, so that the ability checks judge
	// what the harness would see rather than what the adapter says.
	Observe func(t *testing.T, native []byte) ObservedEffect

	// Subject describes a subject the adapter can produce a spawn plan for.
	Subject domain.SubjectUnderTest

	// CompetingRewriteRequest, if set, builds a domain.ProvisionRequest that
	// this adapter recognises as containing more than one entry that would
	// rewrite the intercepted call's input — however that condition is
	// expressed for this adapter (e.g. more than one stub collaborator
	// registering a rewriting hook). Provision on the returned request MUST
	// return an error, per HarnessAdapter.Provision's doc comment. A Config
	// that leaves this nil documents that this adapter has not yet wired a
	// seam for simulating the condition; the corresponding subtest is
	// skipped (never silently passed) with the gap named in the skip
	// reason.
	CompetingRewriteRequest func(sb domain.Sandbox, subject domain.SubjectUnderTest) domain.ProvisionRequest

	// NativeRelease and NativeDispatchFailed synthesise the native payloads of
	// a release call and of a harness-side failure of the dispatch token.
	// Required by the reply ability checks.
	NativeRelease        func(token string) json.RawMessage
	NativeDispatchFailed func(token, reason string) json.RawMessage

	// ArrangePlugin puts a provisioned sandbox into the given condition.
	// Required by CheckPluginDetection.
	ArrangePlugin func(t *testing.T, sb domain.Sandbox, c PluginCondition)
}

// PluginCondition is a condition of the plugin in a provisioned sandbox.
type PluginCondition string

const (
	PluginWorking    PluginCondition = "working"
	PluginMissing    PluginCondition = "missing"
	PluginBroken     PluginCondition = "broken"
	PluginOfOtherRun PluginCondition = "other_run"
)

// ObservedEffect is what a Config.Observe call reports about a native
// payload the adapter emitted.
type ObservedEffect struct {
	Kind             domain.OutcomeKind
	CorrelationToken string
	Reply            string // the reply text of a deliver answer
}

// Run drives the full conformance suite against the adapter cfg describes.
// Every adapter — including the scripted one — must pass it. The suite
// covers:
//   - spawn planning produces an executable plan for the configured subject,
//     and no process is started while planning it
//   - declared capabilities are constant and configuration scopes are
//     enumerated and inspected without error
//   - provisioning installs into the sandbox and deprovisioning removes it
//   - provisioning refuses rather than proceeds when the composed
//     configuration would contain more than one entry that rewrites the
//     intercepted call's input (where the adapter has wired a seam to
//     simulate that condition)
//   - translation converts a native payload to a normalized call and an
//     outcome back to native
//   - the correlation token survives from the pre call to the release call,
//     keys the two together, and carries no test-revealing content
//   - a delivered reply is still recognisable in what the harness observes
//   - a malformed or unrecognised native payload is a handleable error,
//     never a panic
//   - deprovision removes every file provision installed
//   - the environment check answers for every adapter and is honest about
//     what it actually resolves (CheckEnvironment)
//   - the four abilities of direct delivery: supply the reply, link it to its
//     dispatch, choose the moment of release and detect an inactive plugin,
//     required of every adapter
func Run(t *testing.T, cfg Config) {
	t.Helper()

	t.Run("SpawnPlan", func(t *testing.T) { testSpawnPlan(t, cfg) })
	t.Run("CapabilitiesDeclared", func(t *testing.T) { testCapabilitiesDeclared(t, cfg) })
	t.Run("ConfigScopeInspection", func(t *testing.T) { testConfigScopeInspection(t, cfg) })
	t.Run("ProvisionDeprovision", func(t *testing.T) { testProvisionDeprovision(t, cfg) })
	t.Run("ProvisionRefusesCompetingRewriteHooks", func(t *testing.T) { testProvisionRefusesCompetingRewriteHooks(t, cfg) })
	t.Run("ProvisionCoexistsWithPrerenderedFiles", func(t *testing.T) { testProvisionCoexistsWithPrerenderedFiles(t, cfg) })
	t.Run("TranslateBasics", func(t *testing.T) { testTranslateBasics(t, cfg) })
	t.Run("Correlation", func(t *testing.T) { testCorrelation(t, cfg) })
	t.Run("TranslationRoundTrip", func(t *testing.T) { testTranslationRoundTrip(t, cfg) })
	t.Run("MalformedNativePayload", func(t *testing.T) { testMalformedNativePayload(t, cfg) })
	t.Run("Teardown", func(t *testing.T) { testTeardown(t, cfg) })
	t.Run("EnvironmentCheck", func(t *testing.T) { testEnvironmentCheck(t, cfg) })
	t.Run("ScopeAccounting", func(t *testing.T) { testScopeAccounting(t, cfg) })
	t.Run("ScopeIsolationAcrossRuns", func(t *testing.T) { testScopeIsolationAcrossRuns(t, cfg) })
	t.Run("RealScopeUntouched", func(t *testing.T) { testRealScopeUntouched(t, cfg) })
	runAbilities(t, cfg)
}

// newSandbox builds a domain.Sandbox rooted at dir, creating the subject and
// control directories the adapter is allowed to write into.
func newSandbox(t *testing.T, dir string) domain.Sandbox {
	t.Helper()

	sb := domain.Sandbox{
		Key:        domain.RunKey{RunID: "contract-run", TestName: "contract-test", RunNumber: 1},
		Root:       dir,
		SubjectDir: filepath.Join(dir, "subject"),
		ControlDir: filepath.Join(dir, "control"),
	}
	if err := os.MkdirAll(sb.SubjectDir, 0o755); err != nil {
		t.Fatalf("contract: create subject dir: %v", err)
	}
	if err := os.MkdirAll(sb.ControlDir, 0o755); err != nil {
		t.Fatalf("contract: create control dir: %v", err)
	}
	return sb
}

// buildProvisionRequest assembles the minimal request every adapter needs to
// provision a fresh sandbox for the suite's purposes.
func buildProvisionRequest(sb domain.Sandbox, subject domain.SubjectUnderTest) domain.ProvisionRequest {
	return domain.ProvisionRequest{
		Sandbox:         sb,
		Subject:         subject,
		LoggerBundleDir: "",
		InterpreterCmd:  "",
		InterceptorPath: "interceptor",
		InterceptorArgs: []string{"intercept"},
	}
}

// provisionForTest provisions a fresh adapter and sandbox, registering
// cleanup so deprovision always runs even if the calling subtest fails
// partway through.
func provisionForTest(t *testing.T, cfg Config) (domain.HarnessAdapter, domain.Sandbox, domain.Provisioning) {
	t.Helper()

	dir := t.TempDir()
	adapter := cfg.New(t, dir)
	sb := newSandbox(t, dir)

	prov, err := adapter.Provision(testContext(), buildProvisionRequest(sb, cfg.Subject))
	if err != nil {
		t.Fatalf("contract: Provision: %v", err)
	}
	t.Cleanup(func() {
		_ = adapter.Deprovision(testContext(), prov)
	})

	return adapter, sb, prov
}
