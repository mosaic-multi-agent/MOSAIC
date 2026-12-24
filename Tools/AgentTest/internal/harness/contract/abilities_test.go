package contract_test

// The suite's own proof that each ability check can fail: a truthful double
// passes all four, a double with one deliberate defect is caught by the check of
// that ability, and Run fails such a double whatever it declares.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
)

// defects are the deliberate faults an abilityAdapter can have.
type defects struct {
	mangleReply         bool // trims the delivered reply
	refusalLooksSent    bool // a refusal reaches the harness as a delivery
	sharedToken         bool // every dispatch gets the same token
	releaseLosesToken   bool // the release call names another token
	failureLosesToken   bool // the dispatch-failed call names another token
	waitLooksSent       bool // "wait" reaches the harness as a delivery
	lastReplyForAll     bool // every delivery carries the first reply seen
	alwaysActive        bool // the plugin is reported active unconditionally
	acceptsOtherRunMark bool // proof left by another run counts
	neverActive         bool // a working plugin is not reported active
	inactiveNoCause     bool // "inactive" is reported without a cause
	waitCarriesReply    bool // a wait answer carries a reply
	waitAffectsOthers   bool // after a wait, other dispatches are held too
	noReleaseCall       bool // understands no release call
}

type abilityAdapter struct {
	*loyalAdapter
	d       defects
	first   *string
	waiting string // token of the dispatch last answered "wait"
}

func (a *abilityAdapter) TranslateCall(phase domain.InterceptionPhase, native []byte) (domain.InterceptedCall, error) {
	if a.d.noReleaseCall && phase == domain.PhaseRelease {
		return domain.InterceptedCall{}, errors.New("this double has no release call")
	}
	if phase != domain.PhaseRelease && phase != domain.PhaseDispatchFailed {
		call, err := a.loyalAdapter.TranslateCall(phase, native)
		if a.d.sharedToken {
			call.CorrelationToken = "shared"
		}
		return call, err
	}
	call, err := a.loyalAdapter.TranslateCall(phase, native)
	if err != nil {
		return domain.InterceptedCall{}, err
	}
	switch {
	case a.d.sharedToken:
		call.CorrelationToken = "shared"
	case a.d.releaseLosesToken && phase == domain.PhaseRelease,
		a.d.failureLosesToken && phase == domain.PhaseDispatchFailed:
		call.CorrelationToken += "-other"
	}
	return call, nil
}

func (a *abilityAdapter) TranslateOutcome(o domain.InterceptionOutcome, _ domain.InterceptedCall) ([]byte, error) {
	w := wireReply{Kind: string(o.Kind), Reply: o.Reply, Token: o.CorrelationToken}
	switch {
	case a.d.mangleReply && len(w.Reply) > 0:
		w.Reply = w.Reply[:len(w.Reply)-1]
	case a.d.refusalLooksSent && o.Kind == domain.OutcomeHalt,
		a.d.waitLooksSent && o.Kind == domain.OutcomeWait:
		w.Kind = string(domain.OutcomeDeliver)
	case a.d.lastReplyForAll && o.Kind == domain.OutcomeDeliver:
		if a.first == nil {
			first := o.Reply
			a.first = &first
		}
		w.Reply = *a.first
	case a.d.waitCarriesReply && o.Kind == domain.OutcomeWait:
		w.Reply = "early"
	case a.d.waitAffectsOthers && o.Kind == domain.OutcomeDeliver &&
		a.waiting != "" && a.waiting != o.CorrelationToken:
		w.Kind, w.Reply = string(domain.OutcomeWait), ""
	}
	if o.Kind == domain.OutcomeWait {
		a.waiting = o.CorrelationToken
	}
	return json.Marshal(w)
}

// PluginStatus is the loyal double's report with the detection defects applied.
func (a *abilityAdapter) PluginStatus(ctx context.Context, sb domain.Sandbox) (domain.PluginStatus, error) {
	if a.d.alwaysActive {
		return domain.PluginStatus{State: domain.PluginActive}, nil
	}
	status, err := a.loyalAdapter.PluginStatus(ctx, sb)
	if err != nil {
		return status, err
	}
	data, _ := os.ReadFile(filepath.Join(sb.ControlDir, loyalProofName))
	switch {
	case a.d.neverActive && status.State == domain.PluginActive:
		status.State = domain.PluginPending
	case a.d.acceptsOtherRunMark && string(data) == "other":
		status = domain.PluginStatus{State: domain.PluginActive}
	case a.d.inactiveNoCause:
		status.Cause = ""
	}
	return status, nil
}

func abilityNativeRelease(token string) json.RawMessage {
	return json.RawMessage(`{"token":"` + token + `"}`)
}

func abilityNativeDispatchFailed(token, reason string) json.RawMessage {
	return json.RawMessage(`{"token":"` + token + `","reason":"` + reason + `"}`)
}

func abilityConfig(d defects) contract.Config {
	caps := loyalCaps()
	cfg := loyalConfig(func(t *testing.T, dir string) domain.HarnessAdapter {
		return &abilityAdapter{loyalAdapter: &loyalAdapter{caps: caps}, d: d}
	})
	cfg.Name = "ability-double"
	return cfg
}

type abilityCheck func(*testing.T, contract.Config) error

var abilityChecks = map[string]abilityCheck{
	"supply":    contract.CheckReplySupply,
	"linking":   contract.CheckReplyLinking,
	"release":   contract.CheckReleaseControl,
	"detection": contract.CheckPluginDetection,
}

func TestAbilityChecks_TruthfulDoublePassesAllFour(t *testing.T) {
	for name, check := range abilityChecks {
		t.Run(name, func(t *testing.T) {
			if err := check(t, abilityConfig(defects{})); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestAbilityChecks_EachDefectIsCaughtByItsCheck(t *testing.T) {
	cases := []struct {
		name  string
		check string
		d     defects
	}{
		{"mangled reply", "supply", defects{mangleReply: true}},
		{"refusal seen as delivery", "supply", defects{refusalLooksSent: true}},
		{"shared token", "linking", defects{sharedToken: true}},
		{"release loses the token", "linking", defects{releaseLosesToken: true}},
		{"failure loses the token", "linking", defects{failureLosesToken: true}},
		{"same reply for every dispatch", "linking", defects{lastReplyForAll: true}},
		{"wait seen as delivery", "release", defects{waitLooksSent: true}},
		{"always active", "detection", defects{alwaysActive: true}},
		{"proof of another run counts", "detection", defects{acceptsOtherRunMark: true}},
		{"working plugin never active", "detection", defects{neverActive: true}},
		{"inactive without a cause", "detection", defects{inactiveNoCause: true}},
		{"wait carries the reply", "release", defects{waitCarriesReply: true}},
		{"waiting dispatch affects another", "release", defects{waitAffectsOthers: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := abilityChecks[c.check](t, abilityConfig(c.d)); err == nil {
				t.Errorf("the %s check passed a double with this defect", c.check)
			}
		})
	}
}

func TestAbilityChecks_MissingSeamIsAnError(t *testing.T) {
	cases := []struct {
		check string
		drop  func(*contract.Config)
	}{
		{"supply", func(c *contract.Config) { c.NativeRelease = nil }},
		{"linking", func(c *contract.Config) { c.NativeDispatchFailed = nil }},
		{"release", func(c *contract.Config) { c.NativeRelease = nil }},
		{"detection", func(c *contract.Config) { c.ArrangePlugin = nil }},
	}
	for _, c := range cases {
		t.Run(c.check, func(t *testing.T) {
			cfg := abilityConfig(defects{})
			c.drop(&cfg)
			if err := abilityChecks[c.check](t, cfg); err == nil {
				t.Errorf("the %s check passed without its seam", c.check)
			}
		})
	}
}

// lackingDoubleEnv names the double TestRunAgainstLackingDouble drives. Run
// reports through *testing.T, so its failure is observed from a second process.
const lackingDoubleEnv = "CONTRACT_LACKING_DOUBLE"

// lackingDoubles each lack one ability.
var lackingDoubles = map[string]defects{
	"no release call": {noReleaseCall: true},
	"supply":                    {mangleReply: true},
	"linking":                   {lastReplyForAll: true},
	"release":                   {waitLooksSent: true},
	"detection":                 {neverActive: true},
}

func TestRunAgainstLackingDouble(t *testing.T) {
	name := os.Getenv(lackingDoubleEnv)
	if name == "" {
		t.Skip("run by TestRun_AdapterLackingAnAbilityFails")
	}
	contract.Run(t, abilityConfig(lackingDoubles[name]))
}

func TestRun_AdapterLackingAnAbilityFails(t *testing.T) {
	cases := []struct{ double, subtest string }{
		{"no release call", "ReplySupply"},
		{"supply", "ReplySupply"},
		{"linking", "ReplyLinking"},
		{"release", "ReleaseControl"},
		{"detection", "PluginDetection"},
	}
	for _, c := range cases {
		t.Run(c.double, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestRunAgainstLackingDouble$", "-test.v")
			cmd.Env = append(os.Environ(), lackingDoubleEnv+"="+c.double)

			out, err := cmd.CombinedOutput()

			if err == nil {
				t.Errorf("Run passed a double lacking an ability")
			}
			if want := "--- FAIL: TestRunAgainstLackingDouble/" + c.subtest; !strings.Contains(string(out), want) {
				t.Errorf("output has no %q:\n%s", want, out)
			}
		})
	}
}
