package registry_test

// A registry rebuild carries every external entry over without starting or closing a module.

import (
	"reflect"
	"testing"

	"mosaic-deploy/internal/catalog/stack/injections"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

type rebuildOp struct {
	name string
	run  func(t *testing.T, reg registry.Registry) registry.Registry
}

func rebuildOps() []rebuildOp {
	apply := func(t *testing.T, out registry.Registry, err error) registry.Registry {
		t.Helper()
		if err != nil {
			t.Fatalf("rebuild: %v", err)
		}
		return out
	}
	return []rebuildOp{
		{"Rebuild", func(t *testing.T, reg registry.Registry) registry.Registry {
			t.Helper()
			out, err := reg.(registry.Rebuilder).Rebuild()
			return apply(t, out, err)
		}},
		{"RebuildForStack", func(t *testing.T, reg registry.Registry) registry.Registry {
			t.Helper()
			out, err := reg.(registry.Rebuilder).RebuildForStack(injections.Result{})
			return apply(t, out, err)
		}},
	}
}

func TestRebuild_CarriesEveryExternalEntryWithoutRestarting(t *testing.T) {
	for _, op := range rebuildOps() {
		t.Run(op.name, func(t *testing.T) {
			root := makeRoot(t)
			dirs := []string{
				addFakeModule(t, root, "working", newTestFakeModule("fake-kept", "Kept")),
				addFakeModule(t, root, "twin-a", newTestFakeModule("fake-twin", "Twin")),
				addFakeModule(t, root, "twin-b", newTestFakeModule("fake-twin", "Twin")),
			}
			addBrokenModule(t, root, "broken")
			reg := discoverModules(t, root, true)
			before := externalRefs(reg)
			module := resolveTier(t, reg, "fake-kept")
			var starts, stops []int
			for _, dir := range dirs {
				starts, stops = append(starts, startCount(t, dir)), append(stops, stopCount(t, dir))
			}

			rebuilt := op.run(t, op.run(t, reg))

			if len(before) != 4 || !reflect.DeepEqual(externalRefs(rebuilt), before) {
				t.Errorf("external entries after rebuild = %+v, want the four of before: %+v", externalRefs(rebuilt), before)
			}
			if got := resolveTier(t, rebuilt, "fake-kept"); got != module {
				t.Error("the rebuilt registry does not hand out the same running module")
			}
			for i, dir := range dirs {
				if startCount(t, dir) != starts[i] || stopCount(t, dir) != stops[i] {
					t.Errorf("rebuild started or stopped the module in %q", dir)
				}
			}
		})
	}
}

func TestRebuild_NotAllowedModuleStaysListedOnce(t *testing.T) {
	for _, op := range rebuildOps() {
		t.Run(op.name, func(t *testing.T) {
			root := makeRoot(t)
			dir := addFakeModule(t, root, "gated", newTestFakeModule("fake-gated", "Gated"))
			reg := discoverModules(t, root, false)
			before := requireUnavailable(t, reg, "gated")

			rebuilt := op.run(t, reg)

			if got := externalRefs(rebuilt); !reflect.DeepEqual(got, []domain.HarnessRef{before}) {
				t.Errorf("external entries = %+v, want only %+v", got, before)
			}
			if n := startCount(t, dir); n != 0 {
				t.Errorf("module started %d time(s), want never", n)
			}
		})
	}
}

func TestRebuild_NewHarnessWithTheIdOfACarriedModule_ModuleClosedAndRefused(t *testing.T) {
	newcomers := []struct {
		name string
		tier domain.ProvisionTier
		add  func(t *testing.T, root, id string)
	}{
		{"built-in", domain.TierBuiltin, func(_ *testing.T, _, id string) { registerStub(id) }},
		{"descriptor-only", domain.TierDescriptor, func(t *testing.T, root, id string) {
			addDescriptorOnly(t, root, id, "Newcomer")
		}},
	}
	for _, nc := range newcomers {
		for _, op := range rebuildOps() {
			t.Run(nc.name+"/"+op.name, func(t *testing.T) {
				root := makeRoot(t)
				id := uniqueID(t, "late")
				dir := addFakeModule(t, root, "early-module", newTestFakeModule(id, "Early"))
				reg := discoverModules(t, root, true)
				if !containsRef(reg.List(), id) {
					t.Fatalf("module not listed before the rebuild: %+v", reg.List())
				}
				nc.add(t, root, id)

				rebuilt := op.run(t, reg)

				requireContains(t, requireUnavailable(t, rebuilt, "early-module").UnusableReason, id)
				if n := entriesWithID(rebuilt, id); n != 1 {
					t.Fatalf("%d entries have id %q, want 1", n, id)
				}
				if m := resolveTier(t, rebuilt, id); m.Ref().Tier != nc.tier {
					t.Errorf("Resolve(%q) tier = %q, want %q", id, m.Ref().Tier, nc.tier)
				}
				if stopCount(t, dir) != startCount(t, dir) {
					t.Error("the refused module is still running")
				}
			})
		}
	}
}

func TestRebuild_ModuleFolderAddedSinceDiscover_DoesNotAppear(t *testing.T) {
	for _, op := range rebuildOps() {
		t.Run(op.name, func(t *testing.T) {
			root := makeRoot(t)
			addFakeModule(t, root, "early-module", newTestFakeModule("fake-early", "Early"))
			reg := discoverModules(t, root, true)
			before := externalRefs(reg)
			if len(before) != 1 || before[0].ID != "fake-early" {
				t.Fatalf("external entries before the rebuild = %+v, want the early module", before)
			}
			dir := addFakeModule(t, root, "late-module", newTestFakeModule("fake-late", "Late"))

			rebuilt := op.run(t, reg)

			if got := externalRefs(rebuilt); !reflect.DeepEqual(got, before) {
				t.Errorf("external entries = %+v, want only %+v until Deploy restarts", got, before)
			}
			if n := startCount(t, dir); n != 0 {
				t.Errorf("module started %d time(s), want never", n)
			}
		})
	}
}
