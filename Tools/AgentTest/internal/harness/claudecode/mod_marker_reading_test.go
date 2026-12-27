package claudecode_test

import (
	"testing"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/harness/claudecode"
	"mosaic-agent-test/internal/harness/contract"
)

func TestPluginStatus_MarkerInConflict(t *testing.T) {
	var adapter domain.HarnessAdapter = claudecode.New(claudecode.Options{})
	reporter, ok := adapter.(domain.PluginStatusReporter)
	if !ok {
		t.Fatal("the adapter does not report the state of its plugin")
	}

	contract.RunMarkerReading(t, contract.MarkerReadingConfig{
		Reporter: reporter, NotAttached: domain.PluginPending,
	})
}
