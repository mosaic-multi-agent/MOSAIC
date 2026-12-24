package opencodev2_test

// Tests for the declared capabilities. They must be the honest ones for V2: the
// plugin answers the dispatch itself and delivers the supplied reply, so no
// reply is recovered from a child and nothing is linked by start order.

import (
	"reflect"
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/opencodev2"
)

func newAdapterForCaps() *opencodev2.Adapter { return opencodev2.New(opencodev2.Options{}) }

func TestCapabilities_CorrelationIsTheToolCallIDOnEveryPhase(t *testing.T) {
	caps := newAdapterForCaps().Capabilities()

	if caps.CorrelationField != "id" {
		t.Errorf("CorrelationField = %q, want %q", caps.CorrelationField, "id")
	}
}

func TestCapabilities_RegistrationModelIsDirectoryDrop(t *testing.T) {
	if got := newAdapterForCaps().Capabilities().RegistrationModel; got != domain.RegistrationDirectoryDrop {
		t.Errorf("RegistrationModel = %q, want %q", got, domain.RegistrationDirectoryDrop)
	}
}

func TestCapabilities_BridgeKindIsInProcess(t *testing.T) {
	if got := newAdapterForCaps().Capabilities().BridgeKind; got != domain.BridgeInProcess {
		t.Errorf("BridgeKind = %q, want %q", got, domain.BridgeInProcess)
	}
}

func TestCapabilities_ProducibleToolNamesIsTheNormalisedDispatchName(t *testing.T) {
	got := newAdapterForCaps().Capabilities().ProducibleToolNames
	want := []string{domain.DispatchToolName}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ProducibleToolNames = %v, want %v", got, want)
	}
}

func TestCapabilities_ConstantAcrossCallsAndSliceIsFresh(t *testing.T) {
	a := newAdapterForCaps()
	first := a.Capabilities()
	second := a.Capabilities()

	if !reflect.DeepEqual(first, second) {
		t.Errorf("Capabilities differ between calls: %+v vs %+v", first, second)
	}
	if len(first.ProducibleToolNames) == 0 {
		t.Fatalf("ProducibleToolNames is empty")
	}
	first.ProducibleToolNames[0] = "mutated"
	if got := a.Capabilities().ProducibleToolNames[0]; got != domain.DispatchToolName {
		t.Errorf("mutating a returned ProducibleToolNames changed the adapter's declaration to %q", got)
	}
}
