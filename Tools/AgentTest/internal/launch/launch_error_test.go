package launch_test

// Tests that Launch marks an error as "after the launch" only when the subject
// actually ran.

import (
	"context"
	"errors"
	"strings"
	"testing"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/launch"
)

var errDecode = errors.New("decoder: output is not an envelope")

// launchRecovering runs Launch and turns an escaping panic into a test failure.
func launchRecovering(t *testing.T, l domain.SubjectLauncher, plan domain.SpawnPlan) (res domain.SubjectResult, err error) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Launch let a panic escape: %v", r)
		}
	}()
	return l.Launch(context.Background(), plan)
}

func isMarkedLaunched(err error) bool {
	var launched *domain.SubjectLaunchedError
	return errors.As(err, &launched)
}

func TestLaunch_DecoderFailsAfterTheSubjectRan_ErrorIsMarkedAsLaunched(t *testing.T) {
	cases := map[string]struct {
		decoder launch.Decoder
		cause   string
	}{
		"decoder returns an error": {func(commonharness.Response, error) (domain.SubjectResult, error) {
			return domain.SubjectResult{}, errDecode
		}, errDecode.Error()},
		"decoder panics": {func(commonharness.Response, error) (domain.SubjectResult, error) {
			panic("decoder blew up")
		}, "decoder blew up"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			setHelperEnv(t, "success")

			res, err := launchRecovering(t, launch.New(tc.decoder), testPlan(t))

			if !isMarkedLaunched(err) {
				t.Fatalf("Launch error %v is not a *domain.SubjectLaunchedError, want one: the subject ran", err)
			}
			if !strings.Contains(err.Error(), tc.cause) {
				t.Errorf("error text = %q, want it to keep %q", err.Error(), tc.cause)
			}
			if res.Disposition != domain.DispositionInfrastructureStop {
				t.Errorf("Disposition = %q, want %q", res.Disposition, domain.DispositionInfrastructureStop)
			}
		})
	}
}

func TestLaunch_DecoderError_StaysReachableThroughTheMarker(t *testing.T) {
	setHelperEnv(t, "success")
	dec := func(commonharness.Response, error) (domain.SubjectResult, error) {
		return domain.SubjectResult{}, errDecode
	}

	_, err := launchRecovering(t, launch.New(dec), testPlan(t))

	if !isMarkedLaunched(err) {
		t.Fatalf("Launch error %v is not marked as launched", err)
	}
	if !errors.Is(err, errDecode) {
		t.Errorf("errors.Is(err, decoder error) = false, want true")
	}
	if err.Error() != errDecode.Error() {
		t.Errorf("error text = %q, want the decoder's %q unchanged", err.Error(), errDecode.Error())
	}
}

// A subject that never started must not be marked, even when the decoder
// reports its own error for the failed start.
func TestLaunch_SubjectNotStarted_ErrorIsNotMarked(t *testing.T) {
	passThrough := func(_ commonharness.Response, runErr error) (domain.SubjectResult, error) {
		return domain.SubjectResult{Disposition: domain.DispositionSpawnFailed}, runErr
	}
	// The real harness decoders report a failed start through the disposition
	// alone and return no error of their own.
	noError := func(commonharness.Response, error) (domain.SubjectResult, error) {
		return domain.SubjectResult{Disposition: domain.DispositionSpawnFailed}, nil
	}
	failingResolver := func(string) (commonharness.Command, error) {
		return commonharness.Command{}, errors.New("cannot resolve")
	}
	cases := map[string]struct {
		launcher   domain.SubjectLauncher
		executable string
	}{
		"executable cannot be resolved": {launch.New(passThrough, launch.WithResolveExecutable(failingResolver)), "any.cmd"},
		"executable cannot be started":  {launch.New(passThrough), "definitely-not-a-real-executable-xyz-nonexistent"},
		"executable cannot be started, decoder reports no error": {
			launch.New(noError), "definitely-not-a-real-executable-xyz-nonexistent",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			plan := testPlan(t)
			plan.Executable = tc.executable

			res, err := launchRecovering(t, tc.launcher, plan)

			if err == nil {
				t.Fatal("Launch returned no error, want the start failure")
			}
			if isMarkedLaunched(err) {
				t.Errorf("Launch error %v is marked as launched, want unmarked", err)
			}
			if res.Disposition != domain.DispositionSpawnFailed {
				t.Errorf("Disposition = %q, want %q", res.Disposition, domain.DispositionSpawnFailed)
			}
		})
	}
}
