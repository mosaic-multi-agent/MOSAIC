package contract_test

// These tests validate the conformance suite itself (internal/harness/contract),
// not any real harness adapter. They are the suite's own proof that it does
// what it claims: a truthful double passes every obligation, and a double that
// lacks an ability or misreports itself is caught. Real adapters are driven
// against Run in their own test files.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
)

// wireCall is the loyalAdapter's native payload shape.
type wireCall struct {
	Phase           string `json:"phase"`
	Tool            string `json:"tool"`
	Agent           string `json:"agent"`
	AgentInstanceID string `json:"agent_instance_id"`
	TaskDescription string `json:"task_description"`
	Token           string `json:"token"`
}

// wireReply is the loyalAdapter's native outcome-reply shape.
type wireReply struct {
	Kind   string          `json:"kind"`
	Reply  string          `json:"reply,omitempty"`
	Body   json.RawMessage `json:"body,omitempty"`
	Prompt string          `json:"prompt,omitempty"`
	Token  string          `json:"token"`
}

// loyalAdapter is a small, fully-working domain.HarnessAdapter double used
// to prove the suite passes a truthful implementation end to end. It writes
// one marker file per Provision call and removes it on Deprovision, has all
// four direct delivery abilities, and reports its plugin active only on proof
// left by this run.
type loyalAdapter struct {
	caps domain.HarnessCapabilities

	// rewritingScope, when true, makes InspectScopes report one
	// non-isolatable external scope that registers a hook rewriting the
	// intercepted call's input, exercising ScopeFinding.RewritesInput.
	rewritingScope bool
}

func newLoyalAdapter(caps domain.HarnessCapabilities) func(t *testing.T, dir string) domain.HarnessAdapter {
	return func(t *testing.T, dir string) domain.HarnessAdapter {
		return &loyalAdapter{caps: caps}
	}
}

// newLoyalAdapterWithRewritingScope is identical to newLoyalAdapter except
// InspectScopes additionally reports a non-isolatable scope with
// RewritesInput set, so the whole suite (including
// ConfigScopeInspection's RewritesInput/Detail invariant) is exercised
// against a truthful double that actually has such a scope.
func newLoyalAdapterWithRewritingScope(caps domain.HarnessCapabilities) func(t *testing.T, dir string) domain.HarnessAdapter {
	return func(t *testing.T, dir string) domain.HarnessAdapter {
		return &loyalAdapter{caps: caps, rewritingScope: true}
	}
}

func (a *loyalAdapter) ID() string { return "loyal" }

func (a *loyalAdapter) Capabilities() domain.HarnessCapabilities { return a.caps }

func (a *loyalAdapter) ConfigScopes() []domain.ConfigScope {
	scopes := []domain.ConfigScope{
		{Name: "sandbox", InSandbox: true, Isolatable: false},
		{Name: "user", InSandbox: false, Isolatable: true},
	}
	if a.rewritingScope {
		scopes = append(scopes, domain.ConfigScope{Name: "enterprise", InSandbox: false, Isolatable: false})
	}
	return scopes
}

func (a *loyalAdapter) InspectScopes(ctx context.Context) ([]domain.ScopeFinding, error) {
	findings := []domain.ScopeFinding{
		{
			Scope:                    domain.ConfigScope{Name: "user", InSandbox: false, Isolatable: true},
			Neutralized:              true,
			PreservesSubjectFunction: true,
		},
	}
	if a.rewritingScope {
		findings = append(findings, domain.ScopeFinding{
			Scope:         domain.ConfigScope{Name: "enterprise", InSandbox: false, Isolatable: false},
			RewritesInput: true,
			Neutralized:   false,
			Detail:        "the enterprise scope registers a hook that rewrites the intercepted call's input and cannot be neutralized",
		})
	}
	return findings, nil
}

// Provision writes the loyal adapter's marker file, but first honours the
// port's MUST-fail obligation: it refuses when the composed configuration
// would contain more than one entry that rewrites the intercepted call's
// input. For this test double the condition is encoded as more than one
// element in InterceptorArgs — the seam loyalCompetingRewriteRequest triggers
// by passing two args instead of one. Each real adapter uses its own
// registration-model-specific check instead.
func (a *loyalAdapter) Provision(ctx context.Context, req domain.ProvisionRequest) (domain.Provisioning, error) {
	if len(req.InterceptorArgs) > 1 {
		return domain.Provisioning{}, fmt.Errorf("loyal: %d entries in the composed configuration would rewrite the intercepted call's input; refusing rather than proceeding", len(req.InterceptorArgs))
	}

	markerDir := filepath.Join(req.Sandbox.SubjectDir, "loyal-adapter")
	if err := os.MkdirAll(markerDir, 0o755); err != nil {
		return domain.Provisioning{}, fmt.Errorf("loyal: mkdir: %w", err)
	}
	markerFile := filepath.Join(markerDir, "installed.json")
	if err := os.WriteFile(markerFile, []byte(`{"installed":true}`), 0o644); err != nil {
		return domain.Provisioning{}, fmt.Errorf("loyal: write marker: %w", err)
	}

	// Populate ScopeFindings with sandbox-derived scope paths so
	// CheckScopeAccounting can verify that every non-sandbox scope is
	// accounted for. The loyal double's "user" scope is neutralized and lives
	// under the sandbox's control directory so the paths are sandbox-specific,
	// which CheckScopeIsolationAcrossRuns requires.
	userScopePath := filepath.Join(req.Sandbox.ControlDir, "loyal-user-scope", "settings.json")
	findings, _ := a.InspectScopes(ctx)
	// Replace the abstract paths with sandbox-resolved ones so the provisioning
	// carries real, distinct paths per run rather than the empty strings the
	// port-method returns.
	for i, f := range findings {
		if f.Scope.Name == "user" {
			findings[i].Scope.Path = userScopePath
		}
	}
	if a.rewritingScope {
		enterpriseScopePath := filepath.Join(req.Sandbox.ControlDir, "loyal-enterprise-scope", "config.json")
		for i, f := range findings {
			if f.Scope.Name == "enterprise" {
				findings[i].Scope.Path = enterpriseScopePath
			}
		}
	}

	return domain.Provisioning{
		Sandbox:       req.Sandbox,
		Files:         []string{markerFile},
		Dirs:          []string{markerDir},
		ScopeFindings: findings,
	}, nil
}

func (a *loyalAdapter) Deprovision(ctx context.Context, p domain.Provisioning) error {
	for _, f := range p.Files {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("loyal: remove %q: %w", f, err)
		}
	}
	for _, d := range p.Dirs {
		if err := os.Remove(d); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("loyal: remove dir %q: %w", d, err)
		}
	}
	return nil
}

func (a *loyalAdapter) SpawnPlan(ctx context.Context, subject domain.SubjectUnderTest, p domain.Provisioning) (domain.SpawnPlan, error) {
	return domain.SpawnPlan{
		Executable: "loyal-subject",
		Args:       []string{subject.OpeningMessage},
		WorkingDir: p.Sandbox.SubjectDir,
	}, nil
}

func (a *loyalAdapter) TranslateCall(phase domain.InterceptionPhase, native []byte) (domain.InterceptedCall, error) {
	var w wireCall
	if err := json.Unmarshal(native, &w); err != nil {
		return domain.InterceptedCall{}, fmt.Errorf("loyal: malformed native payload: %w", err)
	}
	if phase == domain.PhaseRelease || phase == domain.PhaseDispatchFailed {
		if w.Token == "" {
			return domain.InterceptedCall{}, fmt.Errorf("loyal: no token in %s payload", phase)
		}
		return domain.InterceptedCall{Phase: phase, CorrelationToken: w.Token, Capabilities: a.caps}, nil
	}
	if w.Phase == "" || w.Tool == "" || w.Token == "" {
		return domain.InterceptedCall{}, fmt.Errorf("loyal: unrecognised native payload: %+v", w)
	}
	return domain.InterceptedCall{
		Phase:            phase,
		Identity:         domain.CollaboratorIdentity{ToolName: w.Tool, AgentIdentity: w.Agent},
		Message:          domain.TaskMessage{AgentInstanceID: w.AgentInstanceID, TaskDescription: w.TaskDescription},
		CorrelationToken: w.Token,
		RawPayload:       native,
		Capabilities:     a.caps,
	}, nil
}

// CheckEnvironment implements domain.HarnessAdapter. The loyal double runs
// no interpreter and reports so honestly (InterpreterApplicable false, an
// empty InterpreterCmd), and finds no problem: it exists to prove the whole
// suite passes a truthful implementation end to end.
func (a *loyalAdapter) CheckEnvironment(ctx context.Context) (domain.EnvironmentReport, error) {
	return domain.EnvironmentReport{}, nil
}

func (a *loyalAdapter) TranslateOutcome(outcome domain.InterceptionOutcome, call domain.InterceptedCall) ([]byte, error) {
	reply := wireReply{Kind: string(outcome.Kind), Reply: outcome.Reply, Token: outcome.CorrelationToken}
	return json.Marshal(reply)
}

func loyalNativePre(id domain.CollaboratorIdentity, msg domain.TaskMessage, token string) []byte {
	b, _ := json.Marshal(wireCall{
		Phase: "pre", Tool: id.ToolName, Agent: id.AgentIdentity,
		AgentInstanceID: msg.AgentInstanceID, TaskDescription: msg.TaskDescription, Token: token,
	})
	return b
}

// loyalProofName is the proof file of the loyal double's plugin.
const loyalProofName = "loyal-proof"

// PluginStatus reports active only on proof left by this run.
func (a *loyalAdapter) PluginStatus(_ context.Context, sb domain.Sandbox) (domain.PluginStatus, error) {
	data, err := os.ReadFile(filepath.Join(sb.ControlDir, loyalProofName))
	switch {
	case os.IsNotExist(err):
		return domain.PluginStatus{State: domain.PluginPending}, nil
	case err != nil:
		return domain.PluginStatus{}, err
	case string(data) == sb.Key.RunID:
		return domain.PluginStatus{State: domain.PluginActive}, nil
	}
	return domain.PluginStatus{State: domain.PluginInactive, Cause: "the plugin is broken"}, nil
}

func arrangeLoyalPlugin(t *testing.T, sb domain.Sandbox, c contract.PluginCondition) {
	t.Helper()
	path := filepath.Join(sb.ControlDir, loyalProofName)
	if c == contract.PluginMissing {
		_ = os.Remove(path)
		return
	}
	content := map[contract.PluginCondition]string{
		contract.PluginWorking:    sb.Key.RunID,
		contract.PluginBroken:     "garbage",
		contract.PluginOfOtherRun: "other",
	}
	if err := os.WriteFile(path, []byte(content[c]), 0o644); err != nil {
		t.Fatalf("arranging plugin: %v", err)
	}
}

func loyalObserve(t *testing.T, native []byte) contract.ObservedEffect {
	t.Helper()
	var w wireReply
	if err := json.Unmarshal(native, &w); err != nil {
		t.Fatalf("loyalObserve: malformed reply: %v", err)
	}
	return contract.ObservedEffect{
		Kind:             domain.OutcomeKind(w.Kind),
		Reply:            w.Reply,
		CorrelationToken: w.Token,
	}
}

// loyalCompetingRewriteRequest builds a ProvisionRequest that loyalAdapter
// recognises as having competing input-rewrite hooks and refuses. The loyal
// double's trigger for this condition is more than one element in
// InterceptorArgs — two args stand in for two competing configurations in the
// loyal double's registration model. See loyalAdapter.Provision.
func loyalCompetingRewriteRequest(sb domain.Sandbox, subject domain.SubjectUnderTest) domain.ProvisionRequest {
	return domain.ProvisionRequest{
		Sandbox:         sb,
		Subject:         subject,
		InterceptorPath: "interceptor",
		// Two args: the loyal adapter interprets this as two contributions
		// that would rewrite the intercepted call's input and refuses.
		InterceptorArgs: []string{"intercept", "competing-rewriter"},
	}
}

func loyalSubject() domain.SubjectUnderTest {
	return domain.SubjectUnderTest{
		Identity:       "orchestrator",
		DefinitionPath: "agents/orchestrator.md",
		OpeningMessage: "begin the run",
		Model:          "test-model",
	}
}

// loyalCaps is what the truthful double declares.
func loyalCaps() domain.HarnessCapabilities {
	return domain.HarnessCapabilities{CorrelationField: "token"}
}

// loyalConfig drives the whole suite against adapters built by newAdapter.
func loyalConfig(newAdapter func(t *testing.T, dir string) domain.HarnessAdapter) contract.Config {
	return contract.Config{
		Name:                    "loyal",
		New:                     newAdapter,
		NativePre:               loyalNativePre,
		Observe:                 loyalObserve,
		Subject:                 loyalSubject(),
		CompetingRewriteRequest: loyalCompetingRewriteRequest,
		NativeRelease:           abilityNativeRelease,
		NativeDispatchFailed:    abilityNativeDispatchFailed,
		ArrangePlugin:           arrangeLoyalPlugin,
	}
}

func TestRun_LoyalDouble_PassesWholeSuite(t *testing.T) {
	contract.Run(t, loyalConfig(newLoyalAdapter(loyalCaps())))
}

// TestRun_LoyalDouble_RewritingScope_PassesWholeSuite drives the whole suite
// against a loyal double whose InspectScopes reports a real
// RewritesInput/Detail-carrying finding, so
// ConfigScopeInspection's RewritesInput invariant is exercised against a
// double that actually has such a scope, not just against doubles that
// never set the field.
func TestRun_LoyalDouble_RewritingScope_PassesWholeSuite(t *testing.T) {
	contract.Run(t, loyalConfig(newLoyalAdapterWithRewritingScope(loyalCaps())))
}

// brokenFunctionAdapter declares a scope neutralized while reporting that
// the isolation broke the subject's ability to run — the exact failure mode
// AC8.4 exists to catch: an adapter that isolates a scope at the cost of
// the subject's ability to run must fail the neutralization check, not
// pass it.
type brokenFunctionAdapter struct {
	loyalAdapter
}

func (a *brokenFunctionAdapter) InspectScopes(ctx context.Context) ([]domain.ScopeFinding, error) {
	return []domain.ScopeFinding{
		{
			Scope:                    domain.ConfigScope{Name: "user", InSandbox: false, Isolatable: true},
			Neutralized:              true,
			PreservesSubjectFunction: false,
			FunctionDetail:           "relocating the user scope moved authentication material out of reach; the subject can no longer log in",
		},
	}, nil
}

// TestRun_AdapterThatBreaksSubjectWhileClaimingNeutralization_FailsTheNeutralizationCheck
// pins AC8.4: an adapter that reports Neutralized=true for a scope while
// reporting PreservesSubjectFunction=false must fail the conformance
// suite's neutralization check.
func TestRun_AdapterThatBreaksSubjectWhileClaimingNeutralization_FailsTheNeutralizationCheck(t *testing.T) {
	caps := loyalCaps()
	cfg := contract.Config{
		Name: "broken-function",
		New: func(t *testing.T, dir string) domain.HarnessAdapter {
			return &brokenFunctionAdapter{loyalAdapter{caps: caps}}
		},
		NativePre: loyalNativePre,
		Observe:   loyalObserve,
		Subject:   loyalSubject(),
	}

	// Direct call, no t.Run subtest, for the same reason the dishonest
	// capability doubles above call the check* function directly: a failing
	// verdict here must not mark this test's own *testing.T failed as an
	// unwanted side effect.
	if err := contract.CheckPreservesSubjectFunction(t, cfg); err == nil {
		t.Error("expected the neutralization check to fail against a double that reports Neutralized=true while PreservesSubjectFunction=false, but it reported no error")
	}
}

// TestRun_AdapterThatOnlyInspectsCleanly_PreservesSubjectFunctionByDefault
// pins the companion positive case ContractsDesign.md states explicitly: an
// adapter that neither isolates nor breaks anything reports
// PreservesSubjectFunction=true by not interfering, so the neutralization
// check does not fire for a scope it never neutralized in the first place.
func TestRun_AdapterThatOnlyInspectsCleanly_PreservesSubjectFunctionByDefault(t *testing.T) {
	cfg := contract.Config{
		Name:      "loyal-rewrite",
		New:       newLoyalAdapter(loyalCaps()),
		NativePre: loyalNativePre,
		Observe:   loyalObserve,
		Subject:   loyalSubject(),
	}

	if err := contract.CheckPreservesSubjectFunction(t, cfg); err != nil {
		t.Errorf("neutralization check failed against a loyal double that honestly declares PreservesSubjectFunction=true for its neutralized scope: %v", err)
	}
}

// unaccountedScopeAdapter declares one non-sandbox scope via ConfigScopes but
// its Provision returns empty ScopeFindings, leaving that scope unaccounted
// for. This is the exact failure mode CheckScopeAccounting exists to catch:
// an adapter that enumerates a scope it never inspects reads like "there was
// nothing there" rather than "we did not look."
type unaccountedScopeAdapter struct {
	loyalAdapter
}

func (a *unaccountedScopeAdapter) ConfigScopes() []domain.ConfigScope {
	return []domain.ConfigScope{
		{Name: "user", InSandbox: false, Isolatable: true},
	}
}

func (a *unaccountedScopeAdapter) Provision(ctx context.Context, req domain.ProvisionRequest) (domain.Provisioning, error) {
	markerDir := filepath.Join(req.Sandbox.SubjectDir, "unaccounted-adapter")
	if err := os.MkdirAll(markerDir, 0o755); err != nil {
		return domain.Provisioning{}, fmt.Errorf("unaccounted: mkdir: %w", err)
	}
	markerFile := filepath.Join(markerDir, "installed.json")
	if err := os.WriteFile(markerFile, []byte(`{"installed":true}`), 0o644); err != nil {
		return domain.Provisioning{}, fmt.Errorf("unaccounted: write marker: %w", err)
	}
	// ScopeFindings is deliberately left empty: the "user" scope declared by
	// ConfigScopes is never reported in the provisioning output, which is the
	// condition CheckScopeAccounting must detect and reject.
	return domain.Provisioning{
		Sandbox:       req.Sandbox,
		Files:         []string{markerFile},
		Dirs:          []string{markerDir},
		ScopeFindings: nil,
	}, nil
}

// TestRun_AdapterThatLeavesNonSandboxScopeUnaccounted_FailsTheScopeAccountingCheck
// pins AC9.3: an adapter whose Provision emits zero ScopeFindings while
// ConfigScopes() declares at least one non-sandbox scope must fail
// CheckScopeAccounting. This is the meta-test proving the check actually
// catches violations rather than always succeeding.
func TestRun_AdapterThatLeavesNonSandboxScopeUnaccounted_FailsTheScopeAccountingCheck(t *testing.T) {
	caps := loyalCaps()
	cfg := contract.Config{
		Name: "unaccounted-scope",
		New: func(t *testing.T, dir string) domain.HarnessAdapter {
			return &unaccountedScopeAdapter{loyalAdapter{caps: caps}}
		},
		NativePre: loyalNativePre,
		Observe:   loyalObserve,
		Subject:   loyalSubject(),
	}

	// Direct call, no t.Run subtest, for the same reason the other negative
	// tests above call the check* functions directly: a failing verdict here
	// must not mark this test's own *testing.T failed as an unwanted side
	// effect.
	if err := contract.CheckScopeAccounting(t, cfg); err == nil {
		t.Error("expected CheckScopeAccounting to fail against an adapter whose Provision leaves a declared non-sandbox scope unaccounted for in ScopeFindings, but it reported no error")
	}
}
