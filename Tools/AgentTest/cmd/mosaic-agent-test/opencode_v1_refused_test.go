package main

// OpenCode V1 is refused by the composition root and offered by neither
// frontend: no adapter, decoder or model list is available for it, and the
// refusal names OpenCode V2 as the replacement.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	commonharness "mosaic-common/harness"

	"mosaic-agent-test/internal/authoring"
	"mosaic-agent-test/internal/cli"
	"mosaic-agent-test/internal/preflight"
)

func assertRefusedWithReplacement(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, ErrUnsupportedHarness) {
		t.Fatalf("%s error = %v, want it to wrap ErrUnsupportedHarness", what, err)
	}
	for _, want := range []string{`"opencode-v2"`, "OpenCode V2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s error = %q, want it to contain %q", what, err, want)
		}
	}
}

func TestOpenCodeV1_NewAdapter_IsRefusedNamingV2(t *testing.T) {
	adapter, err := newAdapter(commonharness.HarnessIDOpenCode, adapterOptions{})

	if adapter != nil {
		t.Errorf("newAdapter(opencode) built an adapter %T; none may be built", adapter)
	}
	assertRefusedWithReplacement(t, "newAdapter(opencode)", err)
}

func TestOpenCodeV1_DecoderFor_IsRefusedNamingV2(t *testing.T) {
	dec, err := decoderFor(commonharness.HarnessIDOpenCode)

	if dec != nil {
		t.Error("decoderFor(opencode) returned a decoder; none may be built")
	}
	assertRefusedWithReplacement(t, "decoderFor(opencode)", err)
}

func TestOpenCodeV1_HarnessFactoryBundle_IsRefusedNamingV2(t *testing.T) {
	_, err := newHarnessFactory(adapterOptions{}).Bundle(context.Background(), commonharness.HarnessIDOpenCode)

	assertRefusedWithReplacement(t, "Bundle(opencode)", err)
}

func TestOpenCodeV1_CommandLineSelection_FailsBeforeAnythingRuns(t *testing.T) {
	var stderr bytes.Buffer
	var ran bool
	opts := cliOptions(testDeps(t), io.Discard, &stderr)
	opts.Preflight = func(preflight.Input) (preflight.Plan, authoring.Report) {
		ran = true
		return preflight.Plan{}, authoring.Report{}
	}
	opts.Suite = func(cli.RunConfig) (cli.SuiteRunner, error) {
		ran = true
		return nil, errors.New("suite runner must not be built")
	}

	exit := cli.Execute(context.Background(),
		[]string{"run", "suite.yaml", "--harness", commonharness.HarnessIDOpenCode}, opts)

	if exit != cli.ExitUsage {
		t.Errorf("exit code = %d, want ExitUsage (%d)", exit, cli.ExitUsage)
	}
	if ran {
		t.Error("pre-flight or suite construction ran for OpenCode V1")
	}
	if !strings.Contains(stderr.String(), "OpenCode V2") {
		t.Errorf("stderr = %q, want it to name OpenCode V2", stderr.String())
	}
}

// The TUI selects harnesses and models only from the lists it is given, so
// V1 cannot be selected when neither list holds it.
func TestOpenCodeV1_IsOfferedByNeitherFrontend(t *testing.T) {
	cliOpts := cliOptions(Deps{}, io.Discard, io.Discard)
	tuiOpts, err := tuiOptions(Deps{WorkspaceRoot: "placeholder", HarnessFactory: fakeHarnessFactory{}, HarnessID: "claude-code"}, nil)
	if err != nil {
		t.Fatalf("tuiOptions: %v", err)
	}

	harnesses := map[string][]commonharness.CLIHarness{"CLI": cliOpts.Harnesses, "TUI": tuiOpts.Harnesses}
	for frontend, offered := range harnesses {
		for _, h := range offered {
			if h.ID == commonharness.HarnessIDOpenCode {
				t.Errorf("%s offers OpenCode V1 as a harness", frontend)
			}
		}
	}
	models := map[string][]commonharness.ModelCatalog{"CLI": cliOpts.Models, "TUI": tuiOpts.Models}
	for frontend, offered := range models {
		for _, c := range offered {
			if c.HarnessID == commonharness.HarnessIDOpenCode {
				t.Errorf("%s offers OpenCode V1 models", frontend)
			}
		}
	}
}
