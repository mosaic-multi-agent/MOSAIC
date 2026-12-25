package launch_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/launch"
)

func TestLaunch_ResolveExecutableError_ResultCarriesTheStartError(t *testing.T) {
	launcher := launch.New(
		func(commonharness.Response, error) (domain.SubjectResult, error) {
			return domain.SubjectResult{}, nil
		},
		launch.WithResolveExecutable(func(string) (commonharness.Command, error) {
			return commonharness.Command{}, errors.New("no-such-harness")
		}))

	result, _ := launcher.Launch(context.Background(), domain.SpawnPlan{Executable: "any"})

	if !strings.Contains(result.HarnessError, "no-such-harness") {
		t.Errorf("HarnessError = %q, want the start error", result.HarnessError)
	}
}
