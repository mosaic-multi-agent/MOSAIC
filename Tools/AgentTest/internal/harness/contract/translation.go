package contract

import (
	"fmt"
	"strings"
	"testing"

	"mosaic-agent-test/internal/domain"
)

// CheckTranslationRoundTrip takes one dispatch from its pre call to its
// delivery and reports, as a returned error, whether the delivered content is
// still recognisable in what the harness observes.
//
// t is accepted for setup only; a setup failure is surfaced via t.Fatalf.
func CheckTranslationRoundTrip(t *testing.T, cfg Config) error {
	t.Helper()

	adapter := cfg.New(t, t.TempDir())
	const marker = "distinguishing-round-trip-marker"

	dispatch, err := acceptDispatch(t, cfg, adapter, "Worker", "Worker#1")
	if err != nil {
		return fmt.Errorf("translation round trip: %w", err)
	}
	observed, err := answerRelease(t, cfg, adapter, dispatch, deliverOutcome("respond containing "+marker))
	if err != nil {
		return fmt.Errorf("translation round trip: %w", err)
	}
	if !strings.Contains(observed.Reply, marker) {
		return fmt.Errorf("translation round trip: marker %q not recoverable from observed effect (kind=%q, reply=%q)", marker, observed.Kind, observed.Reply)
	}
	return nil
}

// testTranslationRoundTrip asserts that translating a dispatch's calls and
// answers preserves the outcome's meaning: the content the suite asked the
// adapter to deliver is recognisable in what Config.Observe reports back.
func testTranslationRoundTrip(t *testing.T, cfg Config) {
	t.Helper()
	if err := CheckTranslationRoundTrip(t, cfg); err != nil {
		t.Error(err)
	}
}

// testMalformedNativePayload asserts that an unrecognised or malformed
// native payload is surfaced as a handleable error, never a panic. An
// adapter that crashes the harness's interception point degrades the
// subject's run, so graceful degradation is a contract obligation, not
// politeness. TranslateCall's doc comment states this obligation without a
// phase qualifier, so every call of direct delivery is exercised.
func testMalformedNativePayload(t *testing.T, cfg Config) {
	t.Helper()

	adapter := cfg.New(t, t.TempDir())

	malformed := [][]byte{
		[]byte(`not json at all {{{`),
		[]byte(``),
		[]byte(`{"unexpected_shape_entirely": true}`),
	}

	for _, phase := range []domain.InterceptionPhase{domain.PhasePre, domain.PhaseRelease, domain.PhaseDispatchFailed} {
		for _, payload := range malformed {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("TranslateCall(%s, %q) panicked instead of returning an error: %v", phase, payload, r)
					}
				}()

				call, err := adapter.TranslateCall(phase, payload)
				if err == nil {
					t.Errorf("TranslateCall(%s, %q): expected an error for a malformed or unrecognised payload, got call=%+v", phase, payload, call)
				}
			}()
		}
	}
}
