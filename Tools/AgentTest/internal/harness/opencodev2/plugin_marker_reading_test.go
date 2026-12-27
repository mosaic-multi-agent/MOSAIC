package opencodev2_test

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/contract"
	"mosaic-agent-test/internal/harness/opencodev2"
)

func TestPluginStatus_MarkerInConflict(t *testing.T) {
	var adapter domain.HarnessAdapter = opencodev2.New(opencodev2.Options{})
	reporter, ok := adapter.(domain.PluginStatusReporter)
	if !ok {
		t.Fatal("the adapter does not report the state of its plugin")
	}

	contract.RunMarkerReading(t, contract.MarkerReadingConfig{
		Reporter: reporter, NotAttached: domain.PluginInactive,
	})
}
