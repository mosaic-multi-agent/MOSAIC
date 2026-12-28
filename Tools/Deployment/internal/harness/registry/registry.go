package registry

import (
	"errors"
	"sort"
	"sync"

	"mosaic-deploy/internal/catalog/stack/injections"
	"mosaic-deploy/internal/domain"
)

// ErrHarnessNotFound is returned by Resolve when no harness with the given id has been
// registered or discovered in any tier.
var ErrHarnessNotFound = errors.New("harness not found")

// ErrExternalNotPermitted is matched by the Resolve error when the requested id is the folder
// name of an external module that is not started because AllowExternal is false.
var ErrExternalNotPermitted = errors.New("external harness modules require explicit opt-in")

// Package-level built-in registry. Register is called from init() functions in built-in
// harness packages; the factories are snapshotted by Discover at call time.
var (
	builtinMu        sync.RWMutex
	builtinFactories = make(map[string]BuiltinFactory)
)

// Options configures the Discover call.
type Options struct {
	// MosaicRoot is the root of the MOSAIC repository. Runtime harness folders are discovered
	// under <MosaicRoot>/MosaicDeploy/harnesses/.
	MosaicRoot string

	// AllowExternal enables the external-module tier. When false, no module is started; each
	// appears in List() under its folder name, without id, with Usable == false and
	// RequiresOptIn == true.
	AllowExternal bool

	// GOOS is the target operating system string used for path resolution. If empty the host
	// platform is used. Supplied explicitly so resolution stays testable on any host platform.
	GOOS string

	// ToolMappings, when non-nil, is invoked once per successfully constructed module during
	// Discover. It receives the harness id and the descriptor's own declared tool mappings, and
	// returns the effective mapping set to use for that module. Returning nil means "no config
	// override for this harness; use the descriptor's own declared mappings unchanged."
	//
	// A non-nil return wraps the module in a thin shim whose Descriptor() reflects the
	// effective mappings and whose Tools() temporarily installs the effective mappings on the
	// inner descriptor for the duration of each call — preserving any module-specific
	// post-processing (such as Claude Code's scalar conversion) — then restores.
	//
	// The hook is a function rather than a data map so that registry stays independent of the
	// config package; the composition point supplies a closure over the loaded project-level
	// and user-local configuration.
	ToolMappings func(harnessID string, declared []domain.ToolMapping) []domain.ToolMapping

	// ModelCatalog, when non-nil, is invoked once per successfully constructed module during
	// Discover. It receives the harness id and the descriptor's own declared model catalog, and
	// returns the effective catalog for that module.
	//
	// Returning a catalog with an empty IDs list means "no shared entry for this harness; keep
	// the descriptor's own declared catalog unchanged" — which is what keeps a descriptor-tier or
	// external harness (one the shared catalog does not know) on its own model data rather than
	// emptying it.
	//
	// A non-nil return with a non-empty IDs list installs that catalog on the module's
	// Descriptor(), through the same shallow-copy shim the ToolMappings hook uses: the inner
	// module's own descriptor is never permanently mutated.
	//
	// The hook is a function rather than a direct dependency for the same reason ToolMappings
	// is: it keeps the registry independent of where the data comes from, and lets a test drive
	// the fallback path with a catalog of its own.
	ModelCatalog func(harnessID string, declared domain.ModelCatalog) domain.ModelCatalog

	// BuiltinContentDir is passed to every built-in factory as BuiltinOptions.ContentDir. Nil
	// means MosaicRootContentDirs(MosaicRoot).
	BuiltinContentDir func(harnessDirName string) (string, error)

	// injectionLookup is set by the stack-backed constructors; it names the layer supplying a
	// harness directory so a built-in's injection load failure can be attributed to it.
	injectionLookup func(harnessDirName string) injections.Resolution
}

// Registry is the resolved set of harnesses available in a run. It is produced by Discover
// and consumed by the app layer.
type Registry interface {
	// List returns every discovered harness: first those with an id, sorted by id, then the
	// external modules that cannot be used, which have no id, sorted by folder name. Entries
	// that are not usable carry an UnusableReason.
	List() []domain.HarnessRef

	// Resolve returns the HarnessModule for id. An unknown id, including the empty one, yields
	// a *HarnessNotFoundError, which names the external modules that cannot be used.
	Resolve(id string) (domain.HarnessModule, error)
}

// Register adds a built-in harness factory to the package-level registry. It must be called
// from the harness module's own init() function. Adding a built-in harness costs exactly one
// call to Register.
func Register(id string, factory BuiltinFactory) {
	builtinMu.Lock()
	defer builtinMu.Unlock()
	builtinFactories[id] = factory
}

// toolMappingsModule wraps a HarnessModule with effective tool mappings computed by the
// registry ToolMappings hook. It is created by applyToolMappingsHook when the hook returns
// a non-nil effective mapping set.
//
// Descriptor() returns a shallow copy of the inner descriptor with effective mappings so
// callers that inspect Descriptor().Tools.Mappings see the hook's result without
// permanently mutating the inner's descriptor. Tools() borrows the inner descriptor —
// temporarily installing the effective mappings, delegating to the inner's own Tools()
// implementation (preserving any module-specific post-processing such as Claude Code's
// scalar conversion), then restoring the original declared mappings. This borrow approach
// is correct because the deploy flow is sequential within a single run; no two goroutines
// share a registry module instance.
type toolMappingsModule struct {
	inner     domain.HarnessModule
	desc      *domain.HarnessDescriptor // shallow copy with effective mappings, for Descriptor()
	effective []domain.ToolMapping      // mapping set the hook returned
	declared  []domain.ToolMapping      // inner's original declared mappings, saved for restore
}

func (m *toolMappingsModule) Ref() domain.HarnessRef { return m.inner.Ref() }
func (m *toolMappingsModule) Descriptor() *domain.HarnessDescriptor { return m.desc }
func (m *toolMappingsModule) Close() error { return m.inner.Close() }

// Tools temporarily installs the effective mappings on the inner descriptor, delegates
// to the inner's Tools() (so its own post-processing — e.g. Claude Code's scalar
// conversion — runs with the effective mappings), then restores the declared mappings.
func (m *toolMappingsModule) Tools(req domain.ToolRequest) (domain.ToolResult, error) {
	innerDesc := m.inner.Descriptor()
	innerDesc.Tools.Mappings = m.effective
	defer func() { innerDesc.Tools.Mappings = m.declared }()
	return m.inner.Tools(req)
}

func (m *toolMappingsModule) Frontmatter(req domain.FrontmatterRequest) (domain.FrontmatterPlan, error) {
	return m.inner.Frontmatter(req)
}
func (m *toolMappingsModule) TargetPath(req domain.TargetPathRequest) (string, error) {
	return m.inner.TargetPath(req)
}
func (m *toolMappingsModule) Injection(req domain.InjectionRequest) (string, bool) {
	return m.inner.Injection(req)
}
func (m *toolMappingsModule) HookPlan(req domain.HookPlanRequest) (domain.HookPlan, error) {
	return m.inner.HookPlan(req)
}

// modelCatalogModule wraps a HarnessModule so that Descriptor() returns a shallow copy of
// the inner descriptor with the effective model catalog installed. The inner module's own
// descriptor is never permanently mutated, so the same factory-produced module can be
// discovered multiple times without bleeding one Discover's catalog override into the next.
type modelCatalogModule struct {
	inner domain.HarnessModule
	desc  *domain.HarnessDescriptor // shallow copy with effective models, for Descriptor()
}

func (m *modelCatalogModule) Ref() domain.HarnessRef                   { return m.inner.Ref() }
func (m *modelCatalogModule) Descriptor() *domain.HarnessDescriptor     { return m.desc }
func (m *modelCatalogModule) Close() error                              { return m.inner.Close() }
func (m *modelCatalogModule) Tools(req domain.ToolRequest) (domain.ToolResult, error) {
	return m.inner.Tools(req)
}
func (m *modelCatalogModule) Frontmatter(req domain.FrontmatterRequest) (domain.FrontmatterPlan, error) {
	return m.inner.Frontmatter(req)
}
func (m *modelCatalogModule) TargetPath(req domain.TargetPathRequest) (string, error) {
	return m.inner.TargetPath(req)
}
func (m *modelCatalogModule) Injection(req domain.InjectionRequest) (string, bool) {
	return m.inner.Injection(req)
}
func (m *modelCatalogModule) HookPlan(req domain.HookPlanRequest) (domain.HookPlan, error) {
	return m.inner.HookPlan(req)
}

// applyModelCatalogHook calls the ModelCatalog hook (if set) for the given harness module
// and returns a module whose Descriptor().Models reflects the effective catalog.
//
// When the hook is nil or returns a catalog with an empty IDs list, the module is returned
// unchanged and its descriptor is not mutated — an empty IDs return means "no shared entry
// for this harness; use the descriptor's own declared catalog unchanged."
//
// When the hook returns a catalog with a non-empty IDs list, applyModelCatalogHook wraps
// the module in a modelCatalogModule that presents the effective catalog without permanently
// mutating the inner's descriptor.
func applyModelCatalogHook(id string, mod domain.HarnessModule, hook func(string, domain.ModelCatalog) domain.ModelCatalog) domain.HarnessModule {
	if hook == nil {
		return mod
	}
	declared := mod.Descriptor().Models
	effective := hook(id, declared)
	if len(effective.IDs) == 0 {
		// Empty IDs return means "no shared entry for this harness" — return the module
		// unchanged so its descriptor-sourced catalog remains intact.
		return mod
	}
	// Build a shallow copy of the descriptor with the effective model catalog installed.
	descCopy := *mod.Descriptor()
	descCopy.Models = effective
	return &modelCatalogModule{
		inner: mod,
		desc:  &descCopy,
	}
}

// applyToolMappingsHook calls the ToolMappings hook (if set) for the given harness module
// and returns a module whose Descriptor() and Tools() reflect the effective mappings.
//
// When the hook is nil or returns nil, the module is returned unchanged and its descriptor
// is not mutated — nil return means "no config override for this harness; use the
// descriptor's own declared mappings."
//
// When the hook returns a non-nil effective mapping set, applyToolMappingsHook wraps the
// module in a toolMappingsModule that presents the effective mappings without permanently
// mutating the inner's descriptor. This is important for correctness: in tests (and
// hypothetically in production) the same module or descriptor instance may be reused across
// Discover calls, and a permanent mutation would bleed from one Discover into the next.
//
// applyToolMappingsHook is only called for built-in and descriptor-only modules. External
// modules manage tool resolution through their subprocess protocol rather than through
// Descriptor().Tools.Mappings, so the hook is not applied to them.
func applyToolMappingsHook(id string, mod domain.HarnessModule, hook func(string, []domain.ToolMapping) []domain.ToolMapping) domain.HarnessModule {
	if hook == nil {
		return mod
	}
	declared := mod.Descriptor().Tools.Mappings
	effective := hook(id, declared)
	if effective == nil {
		// Nil return means "no config override for this harness" — return the module
		// unchanged so its declared mappings remain intact.
		return mod
	}
	// Build a shallow copy of the descriptor with effective mappings installed.
	// domain.HarnessDescriptor and domain.ToolSpec are value types, so the shallow copy
	// produces an independent Mappings slice reference without deep-copying the other fields.
	descCopy := *mod.Descriptor()
	descCopy.Tools.Mappings = effective
	return &toolMappingsModule{
		inner:     mod,
		desc:      &descCopy,
		effective: effective,
		declared:  declared,
	}
}

// harnessEntry holds a discovered harness's public ref and its pre-constructed module.
// mod is nil when the harness is not usable (invalid descriptor, load failure).
type harnessEntry struct {
	ref domain.HarnessRef
	mod domain.HarnessModule // nil when not resolvable
	err error                // construction failure of a built-in, nil otherwise
	// injectionDir is the HarnessInjections directory name a built-in asked its content
	// resolver for; empty for other tiers and for built-ins that asked for none.
	injectionDir string
}

// registryImpl is the concrete Registry returned by Discover.
type registryImpl struct {
	entries     map[string]harnessEntry // every harness with an id
	unavailable []domain.HarnessRef     // external modules that cannot be used, by folder name
	refs        []domain.HarnessRef     // deterministically ordered for List()
	opts        *Options                // set by DiscoverForStack so built-ins can be rebuilt
}

// newRegistry orders the list: the entries by id, then the unavailable modules by folder name.
func newRegistry(entries map[string]harnessEntry, unavailable []domain.HarnessRef, opts *Options) *registryImpl {
	sort.Slice(unavailable, func(i, j int) bool { return unavailable[i].DisplayName < unavailable[j].DisplayName })
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	refs := make([]domain.HarnessRef, 0, len(ids)+len(unavailable))
	for _, id := range ids {
		refs = append(refs, entries[id].ref)
	}
	refs = append(refs, unavailable...)
	return &registryImpl{entries: entries, unavailable: unavailable, refs: refs, opts: opts}
}

func (r *registryImpl) List() []domain.HarnessRef {
	return r.refs
}

func (r *registryImpl) Resolve(id string) (domain.HarnessModule, error) {
	e, ok := r.entries[id]
	if !ok {
		return nil, &HarnessNotFoundError{ID: id, Unavailable: append([]domain.HarnessRef(nil), r.unavailable...)}
	}
	if e.mod == nil {
		// Harness exists but is not usable (e.g. invalid descriptor).
		return nil, e.unusableError(id)
	}
	return e.mod, nil
}
