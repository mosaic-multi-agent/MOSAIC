package app_test

// Tests that after saving a price the open session has the same pricing table a
// reload of the saved files would give. They use the real pricing store on
// temporary folders.

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
	"mosaic-log-analyzer/internal/pricing"
)

// pricingFolders is a real store with its two pricing files.
type pricingFolders struct {
	store                   *pricing.Store
	globalFile, projectFile string
}

// newPricingFolders writes the given documents ("" writes no file).
func newPricingFolders(t *testing.T, global, project string) pricingFolders {
	t.Helper()
	globalDir, root := t.TempDir(), t.TempDir()
	f := pricingFolders{
		store:       pricing.NewStore(globalDir, root),
		globalFile:  filepath.Join(globalDir, "pricing.yaml"),
		projectFile: filepath.Join(root, "MosaicLogAnalyzer", "config", "pricing.yaml"),
	}
	for path, content := range map[string]string{f.globalFile: global, f.projectFile: project} {
		if content == "" {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	return f
}

// openSession analyses one openai request for the scenario model with the store
// and returns a service wired with ia.
func openSession(t *testing.T, store domain.PricingStore, ia domain.Interaction) (*app.Service, app.Result) {
	t.Helper()
	const runDir = "/test-logs/20260101T000000Z-abcd"
	const eventFile = runDir + "/GapAgent#1/03_events.jsonl"
	reader := newFakeEventReader()
	reader.addEvents(appTestOrchFile, appTestRunEndEvent())
	ev := appTestInvEndEvent("GapAgent#1", providerGapModel, domain.TokenUsage{
		Input: domain.Tokens(1_000_000), Output: domain.Tokens(500_000),
	})
	ev.InvocationEnd.Provider = "openai"
	reader.addEvents(eventFile, ev)
	src := domain.Source{Kind: domain.SourceLogsRoot, Path: "/test-logs"}
	deps := app.Deps{
		Source: &fakeLogSource{
			classifyFunc: func(string) domain.Source { return src },
			enumerateFunc: func(s domain.Source) (domain.Inventory, []domain.Finding) {
				return domain.Inventory{Source: s, Runs: []domain.RunEntry{{
					Run: appTestRunRef, Dir: runDir, OrchestratorFile: appTestOrchFile,
					Agents: []domain.AgentEntry{{Dir: runDir + "/GapAgent#1", InstanceHint: "GapAgent#1", EventFile: eventFile}},
				}}}, nil
			},
		},
		Reader: reader, Pricing: store, Clock: newFakeClock(),
		Interaction: &alwaysSkippingInteraction{}, WorkDir: "/workdir",
	}
	res, err := app.New(deps).Analyze(context.Background(), app.Request{ExplicitPath: "/test-logs"})
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	deps.Interaction = ia
	return app.New(deps), res
}

var gapKey = domain.PricingKey{Provider: "openai", Model: providerGapModel}

// requireSameAsReload compares what the session's table says about the scenario
// key and its provider with a fresh load of the files.
func requireSameAsReload(t *testing.T, got domain.PricingTable, store domain.PricingStore) domain.PricingTable {
	t.Helper()
	want, _, err := store.Load(context.Background())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	gotEntry, gotFound := got.LookupFor(gapKey.Provider, gapKey.Model)
	wantEntry, wantFound := want.LookupFor(gapKey.Provider, gapKey.Model)
	if gotFound != wantFound || !reflect.DeepEqual(gotEntry, wantEntry) {
		t.Errorf("session entry = %+v (%v), reload gives %+v (%v)", gotEntry, gotFound, wantEntry, wantFound)
	}
	gotExcluded, gotIs := got.Excluded(gapKey)
	wantExcluded, wantIs := want.Excluded(gapKey)
	if gotIs != wantIs || gotExcluded != wantExcluded {
		t.Errorf("session exclusion = %+v (%v), reload gives %+v (%v)", gotExcluded, gotIs, wantExcluded, wantIs)
	}
	gotWrites, gotHas := got.CacheWritesFor(gapKey.Provider)
	wantWrites, wantHas := want.CacheWritesFor(gapKey.Provider)
	if gotHas != wantHas || !reflect.DeepEqual(gotWrites, wantWrites) {
		t.Errorf("session durations = %+v, reload gives %+v", gotWrites, wantWrites)
	}
	if got.Currency() != want.Currency() || got.Len() != want.Len() {
		t.Errorf("session currency/len = %s/%d, reload gives %s/%d", got.Currency(), got.Len(), want.Currency(), want.Len())
	}
	return want
}

const openaiStated = "providers:\n  openai:\n    cache_write_durations: [\"30m\", \"12h\"]\n" +
	"    assumed_cache_write_duration: \"30m\"\n"

func TestSavePrice_SessionTableEqualsReload(t *testing.T) {
	cases := []struct {
		name, global, project, level string
	}{
		{"durations in the project file, saved for all projects", "", openaiStated, "global"},
		{"durations in the project file, saved for this project", "", openaiStated, "project"},
		{"durations in the global file, saved for all projects", openaiStated, "", "global"},
		{"durations in the global file, saved for this project", openaiStated, "", "project"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newPricingFolders(t, c.global, c.project)
			ia := fieldScript(durationAnswers, "272001", longDurationAnswers)
			ia.levelOption = c.level
			svc, res := openSession(t, f.store, ia)

			report, err := svc.ResolvePricingGaps(context.Background(), res.Session, res.Report)
			if err != nil {
				t.Fatalf("ResolvePricingGaps: %v", err)
			}

			reloaded := requireSameAsReload(t, res.Session.Table(), f.store)
			entry, found := reloaded.LookupFor(gapKey.Provider, gapKey.Model)
			if !found || !entry.UsesOwnDurations() {
				t.Errorf("reload = %+v (%v), want the own-durations entry", entry, found)
			}
			if report.HasUnpricedModels() {
				t.Errorf("the model must be priced after saving; unpriced: %v", report.UnpricedModels)
			}
		})
	}
}

// A global entry in a currency other than the project file's is not used, so the
// session must report it as excluded, as a reload does.
func TestSavePrice_GlobalSaveUnderCurrencyMismatch_ExcludesTheKeyLikeAReload(t *testing.T) {
	f := newPricingFolders(t, "currency: \"EUR\"\n", "currency: \"USD\"\n")
	ia := fieldScript(standardAnswers, "", nil)
	ia.levelOption = "global"
	svc, res := openSession(t, f.store, ia)

	report, err := svc.ResolvePricingGaps(context.Background(), res.Session, res.Report)
	if err != nil {
		t.Fatalf("ResolvePricingGaps: %v", err)
	}

	requireSameAsReload(t, res.Session.Table(), f.store)
	excluded, ok := res.Session.Table().Excluded(gapKey)
	want := domain.ExcludedPrice{Key: gapKey, Level: domain.LevelGlobal, Path: f.globalFile, Currency: domain.CurrencyEUR}
	if !ok || excluded != want {
		t.Errorf("Excluded = %+v (%v), want %+v", excluded, ok, want)
	}
	_, reloaded := openSession(t, f.store, &alwaysSkippingInteraction{})
	if !reflect.DeepEqual(report.UnpricedReasons, reloaded.Report.UnpricedReasons) {
		t.Errorf("unpriced reasons = %+v, reload gives %+v", report.UnpricedReasons, reloaded.Report.UnpricedReasons)
	}
}

func TestSavePrice_GlobalSaveUnderCurrencyMismatch_KeepsTheProjectEntry(t *testing.T) {
	project := "currency: \"USD\"\nproviders:\n  openai:\n    models:\n      shared-model:\n" +
		"        input: \"1\"\n        cache_read: \"1\"\n        cache_write_5m: \"1\"\n        cache_write_1h: \"1\"\n        output: \"1\"\n"
	f := newPricingFolders(t, "currency: \"EUR\"\n", project)
	ia := fieldScript(standardAnswers, "", nil)
	ia.levelOption = "global"
	svc, res := openSession(t, f.store, ia)

	if _, err := svc.EditModelPricing(context.Background(), res.Session, res.Report, gapKey); err != nil {
		t.Fatalf("EditModelPricing: %v", err)
	}

	requireSameAsReload(t, res.Session.Table(), f.store)
}
