package registry_test

// Modules that cannot be used stay listed with their reason and are named when a harness id is
// unknown.

import (
	"errors"
	"reflect"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/registry"
)

func TestExternalUnavailable_FailedModules_ListedWithTheirReason(t *testing.T) {
	ownWords := newTestFakeModule("unused", "Unused")
	ownWords.HandshakeError = "licence file is missing"
	oldVersion := newTestFakeModule("fake-old", "Old")
	oldVersion.ResponseVersion = "2.0"
	cases := []struct {
		name string
		add  func(t *testing.T, root string)
		want []string
	}{
		{"error in the module's words", func(t *testing.T, root string) {
			addFakeModule(t, root, "failing", ownWords)
		}, []string{"licence file is missing"}},
		{"exits without answering", func(t *testing.T, root string) {
			addBrokenModule(t, root, "failing")
		}, nil},
		{"other protocol version", func(t *testing.T, root string) {
			addFakeModule(t, root, "failing", oldVersion)
		}, []string{"2.0"}},
		{"refused description", func(t *testing.T, root string) {
			addFakeModule(t, root, "failing", newTestFakeModule("", "No Id"))
		}, []string{"id:"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := makeRoot(t)
			addFakeModule(t, root, "working", newTestFakeModule("fake-working", "Working"))
			tc.add(t, root)

			reg := discoverModules(t, root, true)

			ref := requireUnavailable(t, reg, "failing")
			requireContains(t, ref.UnusableReason, tc.want...)
			resolveTier(t, reg, "fake-working")
		})
	}
}

func TestExternalUnavailable_ListedAfterAllHarnessesSortedByFolder(t *testing.T) {
	root := makeRoot(t)
	addDescriptorOnly(t, root, "zz-descriptor", "Last Descriptor")
	addBrokenModule(t, root, "b-broken")
	addBrokenModule(t, root, "a-broken")
	addFakeModule(t, root, "c-working", newTestFakeModule("zz-working", "Working"))

	reg := discoverModules(t, root, true)

	refs := reg.List()
	if len(refs) < 4 {
		t.Fatalf("List = %+v, want at least 4 entries", refs)
	}
	var tail []string
	for _, ref := range refs[len(refs)-2:] {
		tail = append(tail, ref.DisplayName)
	}
	if !reflect.DeepEqual(tail, []string{"a-broken", "b-broken"}) {
		t.Errorf("last entries = %v, want the unavailable modules by folder name", tail)
	}
	for i, ref := range refs[:len(refs)-2] {
		if ref.ID == "" || (i > 0 && refs[i-1].ID > ref.ID) {
			t.Errorf("entries with an id must come first, sorted by id: %+v", refs)
		}
	}
}

func requireNotFound(t *testing.T, reg registry.Registry, id string) (*registry.HarnessNotFoundError, error) {
	t.Helper()
	m, err := reg.Resolve(id)
	var notFound *registry.HarnessNotFoundError
	if m != nil || !errors.As(err, &notFound) {
		t.Fatalf("Resolve(%q) = (%v, %v), want *registry.HarnessNotFoundError", id, m, err)
	}
	return notFound, err
}

func TestResolveUnknownID_ErrorListsEveryUnavailableModule(t *testing.T) {
	for _, id := range []string{"no-such-harness", ""} {
		t.Run("id="+id, func(t *testing.T) {
			root := makeRoot(t)
			addBrokenModule(t, root, "b-broken")
			addBrokenModule(t, root, "a-broken")
			reg := discoverModules(t, root, true)
			first, second := moduleRef(t, reg, "a-broken"), moduleRef(t, reg, "b-broken")

			notFound, err := requireNotFound(t, reg, id)

			if notFound.ID != id || !reflect.DeepEqual(notFound.Unavailable, []domain.HarnessRef{first, second}) {
				t.Errorf("error = %+v, want id %q and both modules in List order", notFound, id)
			}
			if !errors.Is(err, registry.ErrHarnessNotFound) || errors.Is(err, registry.ErrExternalNotPermitted) {
				t.Errorf("error %v must match ErrHarnessNotFound only", err)
			}
			want := `harness not found: "` + id + `"; unavailable external modules: a-broken: ` +
				first.UnusableReason + "; b-broken: " + second.UnusableReason
			if err.Error() != want {
				t.Errorf("Error() = %q, want %q", err.Error(), want)
			}
		})
	}
}

func TestResolveUnknownID_NoUnavailableModules_PlainMessage(t *testing.T) {
	reg := discoverModules(t, makeRoot(t), true)

	_, err := requireNotFound(t, reg, "no-such-harness")

	if want := `harness not found: "no-such-harness"`; err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
}

func TestResolveFolderNameOfNotAllowedModule_AlsoReportsNotPermitted(t *testing.T) {
	root := makeRoot(t)
	addBrokenModule(t, root, "gated-module")
	reg := discoverModules(t, root, false)

	_, err := requireNotFound(t, reg, "gated-module")

	if !errors.Is(err, registry.ErrExternalNotPermitted) || !errors.Is(err, registry.ErrHarnessNotFound) {
		t.Errorf("error %v must match both ErrHarnessNotFound and ErrExternalNotPermitted", err)
	}
	requireContains(t, err.Error(), "gated-module", notAllowedFlag)
	_, other := requireNotFound(t, reg, "something-else")
	if errors.Is(other, registry.ErrExternalNotPermitted) {
		t.Errorf("error %v for an unrelated id must not report not permitted", other)
	}
	requireContains(t, other.Error(), "gated-module", notAllowedFlag)
}

func TestResolveFolderNameOfFailedModule_DoesNotReportNotPermitted(t *testing.T) {
	root := makeRoot(t)
	addBrokenModule(t, root, "failed-module")
	reg := discoverModules(t, root, true)

	_, err := requireNotFound(t, reg, "failed-module")

	if errors.Is(err, registry.ErrExternalNotPermitted) {
		t.Errorf("error %v must not report not permitted for an allowed module", err)
	}
}
