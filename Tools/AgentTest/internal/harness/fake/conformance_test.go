package fake_test

// The configuration with which the scripted adapter is driven through the
// reusable adapter conformance suite (internal/harness/contract). The suite
// runs in conformance_direct_test.go, with no special case for "the fake one"
// anywhere in it.

import (
	"encoding/json"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
	"mosaic-agent-test/internal/harness/fake"
)

type wireReply struct {
	Kind  string          `json:"kind"`
	Body  json.RawMessage `json:"body,omitempty"`
	Token string          `json:"token"`
}

func conformanceObserve(t *testing.T, native []byte) contract.ObservedEffect {
	t.Helper()
	var w wireReply
	if err := json.Unmarshal(native, &w); err != nil {
		t.Fatalf("conformanceObserve: malformed reply: %v", err)
	}
	return contract.ObservedEffect{
		Kind:             domain.OutcomeKind(w.Kind),
		CorrelationToken: w.Token,
	}
}

func newConformanceConfig() contract.Config {
	return contract.Config{
		Name: "fake",
		New: func(t *testing.T, dir string) domain.HarnessAdapter {
			return fake.New(fake.Options{})
		},
		NativePre: nativePre,
		Observe:   conformanceObserve,

		NativeRelease:        nativeRelease,
		NativeDispatchFailed: nativeDispatchFailed,
		ArrangePlugin:        arrangePlugin,
		Subject: domain.SubjectUnderTest{
			Identity:       "orchestrator",
			DefinitionPath: "agents/orchestrator.md",
			OpeningMessage: "begin the run",
			Model:          "test-model",
		},
	}
}
