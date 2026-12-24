package fake_test

// Concurrent-use safety test for the scripted fake adapter.
//
// The composition root hands one Adapter value to every attempt. Under a
// concurrency bound above 1, TranslateCall and TranslateOutcome are called
// from many goroutines at once against the same value. Run with -race.

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/fake"
)

// makeNativeCall encodes a minimal fake-native pre-phase payload for the given
// collaborator tool name and token. It uses the private wire shape the fake
// package tests have always driven — see fake_test.go for its definition —
// encoded here from first principles so this test has no dependency on the
// test-internal helpers of another file.
//
// AgentIdentity is left empty so the collaborator's canonical key equals
// ToolName alone, matching the script keys this test constructs.
func makeNativeCall(tool, token string) []byte {
	b, _ := json.Marshal(map[string]string{
		"phase": "pre",
		"tool":  tool,
		"token": token,
	})
	return b
}

// TestFakeAdapter_ConcurrentTranslateCallAndTranslateOutcome_ProducesNoDataRaces
// runs many goroutines each performing a complete pre-phase TranslateCall
// followed by a TranslateOutcome on the same shared adapter. The race detector
// will flag any unguarded concurrent write to the recorded invocations.
func TestFakeAdapter_ConcurrentTranslateCallAndTranslateOutcome_ProducesNoDataRaces(t *testing.T) {
	const goroutines = 20

	adapter := fake.New(fake.Options{})

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		i := i
		go func() {
			defer wg.Done()
			tool := fmt.Sprintf("tool-%03d", i)
			token := fmt.Sprintf("token-%03d", i)

			// Pre phase — translate the call.
			preNative := makeNativeCall(tool, token)
			preCall, err := adapter.TranslateCall(domain.PhasePre, preNative)
			if err != nil {
				t.Errorf("goroutine %d: TranslateCall(PhasePre) returned error: %v", i, err)
				return
			}

			// Translate the outcome — this appends to invocations.
			outcome := domain.InterceptionOutcome{
				Kind:             domain.OutcomePassthrough,
				CorrelationToken: token,
			}
			if _, err := adapter.TranslateOutcome(outcome, preCall); err != nil {
				t.Errorf("goroutine %d: TranslateOutcome returned error: %v", i, err)
			}
		}()
	}
	wg.Wait()

	if got := len(adapter.Invocations()); got != goroutines {
		t.Errorf("Invocations() has %d entries, want %d", got, goroutines)
	}
}
