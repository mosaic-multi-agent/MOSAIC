package registry_test

// Id conflicts: an id belongs to one harness only, and a module never takes it over.

import (
	"errors"
	"os"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

func requireContains(t *testing.T, text string, fragments ...string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(text, fragment) {
			t.Errorf("%q does not contain %q", text, fragment)
		}
	}
}

// incumbent is a harness that holds an id before any module reports it.
type incumbent struct {
	name        string
	tier        domain.ProvisionTier
	tierWord    string
	displayName func(id string) string
	add         func(t *testing.T, root, id string)
}

func incumbents() []incumbent {
	return []incumbent{
		{"built-in", domain.TierBuiltin, "built",
			func(id string) string { return id + "-display" },
			func(_ *testing.T, _, id string) { registerStub(id) }},
		{"descriptor-only", domain.TierDescriptor, "descriptor",
			func(string) string { return "Held By Descriptor" },
			func(t *testing.T, root, id string) { addDescriptorOnly(t, root, id, "Held By Descriptor") }},
	}
}

func registerStub(id string) {
	registry.Register(id, func(registry.BuiltinOptions) (domain.HarnessModule, error) {
		return stubModule(id), nil
	})
}

func entriesWithID(reg registry.Registry, id string) int {
	n := 0
	for _, ref := range reg.List() {
		if ref.ID == id {
			n++
		}
	}
	return n
}

func TestExternalConflict_IdOfAnotherHarness_ModuleRefused(t *testing.T) {
	for _, inc := range incumbents() {
		// Folder names on both sides of the harness's own folder, so order cannot matter.
		for _, folder := range []string{"0-module", "zz-module"} {
			t.Run(inc.name+"/"+folder, func(t *testing.T) {
				root := makeRoot(t)
				id := uniqueID(t, "held")
				inc.add(t, root, id)
				dir := addFakeModule(t, root, folder, newTestFakeModule(id, "Intruder"))

				reg := discoverModules(t, root, true)

				ref := requireUnavailable(t, reg, folder)
				requireContains(t, ref.UnusableReason, id, inc.displayName(id))
				// The id, the display name and the paths under root can spell the tier word
				// themselves, so they are removed before looking for it.
				rest := ref.UnusableReason
				for _, own := range []string{root, inc.displayName(id), id} {
					rest = strings.ReplaceAll(rest, own, "")
				}
				requireContains(t, strings.ToLower(rest), inc.tierWord)
				if n := entriesWithID(reg, id); n != 1 {
					t.Fatalf("%d entries have id %q, want 1", n, id)
				}
				if m := resolveTier(t, reg, id); m.Ref().Tier != inc.tier || !m.Ref().Usable {
					t.Errorf("Resolve(%q).Ref() = %+v, want the usable %s harness", id, m.Ref(), inc.name)
				}
				if stopCount(t, dir) != startCount(t, dir) {
					t.Error("a refused module is still running after Discover returned")
				}
			})
		}
	}
}

func TestExternalConflict_UnusableDescriptorStillHoldsItsId(t *testing.T) {
	root := makeRoot(t)
	addDescriptorOnly(t, root, "held-unusable", "Held Unusable")
	writeTierFiles(t, root, "held-unusable", tierStr(tierNoVersionDoc), nil)
	addFakeModule(t, root, "intruder", newTestFakeModule("held-unusable", "Intruder"))

	reg := discoverModules(t, root, true)

	requireContains(t, requireUnavailable(t, reg, "intruder").UnusableReason, "held-unusable", "Held Unusable")
	_, err := reg.Resolve("held-unusable")
	if err == nil || !strings.Contains(err.Error(), "HarnessInjections.md") {
		t.Errorf("Resolve = %v, want the descriptor harness's own error", err)
	}
}

func TestExternalConflict_FailedBuiltinStillHoldsItsId(t *testing.T) {
	root := makeRoot(t)
	id := uniqueID(t, "broken-builtin")
	cause := errors.New("built-in content missing")
	registry.Register(id, func(registry.BuiltinOptions) (domain.HarnessModule, error) { return nil, cause })
	addFakeModule(t, root, "intruder", newTestFakeModule(id, "Intruder"))

	reg := discoverModules(t, root, true)

	requireContains(t, requireUnavailable(t, reg, "intruder").UnusableReason, id)
	if _, err := reg.Resolve(id); !errors.Is(err, cause) {
		t.Errorf("Resolve(%q) = %v, want the built-in's construction error", id, err)
	}
}

func TestExternalConflict_ModulesSharingAnId_AllRefused(t *testing.T) {
	root := makeRoot(t)
	folders := []string{"twin-b", "twin-a", "twin-c"}
	dirs := map[string]string{}
	for _, folder := range folders {
		dirs[folder] = addFakeModule(t, root, folder, newTestFakeModule("fake-shared", "Twin"))
	}
	addFakeModule(t, root, "bystander", newTestFakeModule("fake-bystander", "Bystander"))

	reg := discoverModules(t, root, true)

	for _, folder := range folders {
		reason := requireUnavailable(t, reg, folder).UnusableReason
		requireContains(t, reason, "fake-shared")
		for _, other := range folders {
			if other != folder {
				requireContains(t, reason, other)
			}
		}
		if stopCount(t, dirs[folder]) != startCount(t, dirs[folder]) {
			t.Errorf("refused module %q is still running after Discover returned", folder)
		}
	}
	if _, err := reg.Resolve("fake-shared"); !errors.Is(err, registry.ErrHarnessNotFound) {
		t.Errorf("Resolve(shared id) = %v, want ErrHarnessNotFound", err)
	}
	resolveTier(t, reg, "fake-bystander")
}

func TestExternalConflict_ModulesSharingTheIdOfABuiltin_AllRefused(t *testing.T) {
	root := makeRoot(t)
	id := uniqueID(t, "held")
	registerStub(id)
	addFakeModule(t, root, "twin-a", newTestFakeModule(id, "Twin"))
	addFakeModule(t, root, "twin-b", newTestFakeModule(id, "Twin"))

	reg := discoverModules(t, root, true)

	for _, folder := range []string{"twin-a", "twin-b"} {
		requireContains(t, requireUnavailable(t, reg, folder).UnusableReason, id)
	}
	if m := resolveTier(t, reg, id); m.Ref().Tier != domain.TierBuiltin {
		t.Errorf("Resolve(%q) tier = %q, want built-in", id, m.Ref().Tier)
	}
}

func TestExternalConflict_FailedModuleNamedLikeAHarness_DoesNotHideIt(t *testing.T) {
	for _, inc := range incumbents() {
		for _, allowed := range []bool{true, false} {
			t.Run(inc.name+map[bool]string{true: "/allowed", false: "/not-allowed"}[allowed], func(t *testing.T) {
				root := makeRoot(t)
				id := uniqueID(t, "named")
				if inc.tier == domain.TierDescriptor {
					// The folder named like the id belongs to the module, so the descriptor
					// harness lives in another one.
					dir := harnessFolder(root, "held-descriptor")
					must(t, os.MkdirAll(dir, 0o755))
					writeHarnessYAML(t, dir, id, "Held By Descriptor")
				} else {
					inc.add(t, root, id)
				}
				addBrokenModule(t, root, id)

				reg := discoverModules(t, root, allowed)

				requireUnavailable(t, reg, id)
				if m := resolveTier(t, reg, id); m.Ref().Tier != inc.tier {
					t.Errorf("Resolve(%q) tier = %q, want %q", id, m.Ref().Tier, inc.tier)
				}
			})
		}
	}
}
