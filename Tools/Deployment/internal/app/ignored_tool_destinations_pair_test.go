package app_test

// ignored_tool_destinations_pair_test.go verifies the warning about ignored tool_destinations
// entries in the flows with two harnesses or many agents (transform, promote), and that it
// leaves the JSON document of the command line intact.

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/cli"
	"mosaic-deploy/internal/config"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

func entriesFor(ids ...string) config.ToolDestinationsByHarness {
	entries := config.ToolDestinationsByHarness{}
	for _, id := range ids {
		entries[id] = []domain.ToolMapping{tdMain("web", "fetch")}
	}
	return entries
}

func TestIgnoredDestinations_Transform_ConsidersSourceAndTargetAndWarnsOnce(t *testing.T) {
	for _, tc := range []struct {
		name           string
		external       []string
		entries        []string
		named, unnamed []string
	}{
		{"external source", []string{hClaude}, []string{hClaude, hOpen}, []string{hClaude}, []string{hOpen}},
		{"external target", []string{hOpen}, []string{hClaude, hOpen}, []string{hOpen}, []string{hClaude}},
		{"both external", []string{hClaude, hOpen}, []string{hClaude, hOpen}, []string{hClaude, hOpen}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestExternalTransform(t, tc.external...)
			r.deps.UserConfig.(*spyUserConfig).cfg.ToolDestinations = entriesFor(tc.entries...)

			r.mustRun(r.request())

			requireOneIgnoredWarning(t, r.spy.Stub.Notices(), append(tc.named, "user-config.yaml"), tc.unnamed...)
		})
	}
}

func TestIgnoredDestinations_TransformBetweenBuiltinHarnesses_DoesNotWarn(t *testing.T) {
	r := newTestExternalTransform(t)
	r.deps.UserConfig.(*spyUserConfig).cfg.ToolDestinations = entriesFor(hClaude, hOpen)

	r.mustRun(r.request())

	if got := destinationWarnings(r.spy.Stub.Notices()); len(got) != 0 {
		t.Errorf("warnings = %+v, want none", got)
	}
}

// newTestPromoteWithEntries is a promote session from the external module with tool_destinations
// entries for it in the project configuration.
func newTestPromoteWithEntries(t *testing.T) (app.Service, *batchSpy, string) {
	t.Helper()
	module := newTestTextModule(t, bothRegions("1.0.0", "2.0.0"))
	discovered, err := registry.Discover(registry.Options{MosaicRoot: module.root, AllowExternal: true})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	mod, err := discovered.Resolve(textHarnessID)
	if err != nil {
		t.Fatalf("resolve %s: %v", textHarnessID, err)
	}
	t.Cleanup(func() { _ = mod.Close() })

	var srcs []batchSrc
	for _, file := range promoteFailureFiles {
		srcs = append(srcs, batchSrc{File: file, Full: true})
	}
	ls := newBatchLayers(t, "only")
	spy := batchSpyFor(t, ls, promoteFailureFiles...)
	spy.oneByID[domain.QPromoteCategory] = chosen("Audit")
	deps := ls.deps(t, spy)
	deps.Registry = textRegistry{discovered: discovered, builtin: rbModule(t, hClaude)}
	cfg := config.DefaultToolConfig()
	cfg.ToolDestinations = entriesFor(textHarnessID)
	deps.ToolConfig = &stubToolConfig{cfg: cfg}
	return app.New(deps), spy, writeBatchFolder(t, srcs...)
}

func TestIgnoredDestinations_PromoteOneAgent_WarnsOnce(t *testing.T) {
	svc, spy, dir := newTestPromoteWithEntries(t)

	_, err := svc.Promote(context.Background(), app.PromoteRequest{
		FilePath: filepath.Join(dir, "alpha.md"), Category: "Audit", HarnessID: textHarnessID,
	})

	if err != nil {
		t.Fatalf("Promote: %v", err)
	}
	requireOneIgnoredWarning(t, spy.Stub.Notices(), []string{"tool-config.yaml", textHarnessID}, "user-config.yaml")
}

func TestIgnoredDestinations_PromoteBatch_WarnsOnceForTheWholeBatch(t *testing.T) {
	svc, spy, dir := newTestPromoteWithEntries(t)

	_, err := svc.PromoteBatch(context.Background(),
		app.PromoteBatchRequest{HarnessID: textHarnessID, AgentsDir: dir})

	if err != nil {
		t.Fatalf("PromoteBatch: %v", err)
	}
	requireOneIgnoredWarning(t, spy.Stub.Notices(), []string{"tool-config.yaml", textHarnessID}, "user-config.yaml")
}

func TestIgnoredDestinations_JsonOutput_StdoutStaysOneDocumentAndStderrWarns(t *testing.T) {
	env := newTdEnv(t)
	env.extDeploy()
	env.setEntries(true, true, tdMain("web", "fetch"), tdHarnessID)
	deps, _ := env.deps(tdTierRegistry(tdSpecAfter(), domain.TierExternal))
	var out, errOut bytes.Buffer
	deps.Interaction = cli.NewInteraction(cli.PreAnswers{}, deps.Todo, &errOut)

	code := cli.Run(context.Background(), []string{"update", "--harness", tdHarnessID,
		"--workspace", env.ws, "--auto-confirm", "--output", "json"}, app.New(deps), &out, &errOut)

	if code != cli.ExitSuccess {
		t.Fatalf("exit code = %d, want success; stderr: %s", code, errOut.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, out.String())
	}
	if !strings.Contains(errOut.String(), "tool_destinations") {
		t.Errorf("stderr %q does not show the warning", errOut.String())
	}
}
