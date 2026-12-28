package registry

// stack_discover.go builds and rebuilds the built-in harness modules from the catalog stack in
// effect for a run.
//
// Rebuild mechanism: the stack's injections result decides, per harness, which layer's
// HarnessInjections directory a built-in reads. DiscoverForStack runs Discover with a content
// directory resolver backed by that result and remembers the options. When the stack changes
// (the TUI catalogue reload), Rebuild re-runs only the built-in factories against the new
// stack's result and returns a new Registry; descriptor-only and external entries are carried
// over. The running external modules are the only state the old and the new registry share, so
// a service holding the old one keeps its own stack's content.
//
// A harness whose injections no layer supplies still gets a listed entry that is not usable;
// resolving it returns an error that wraps the *injections.NotSuppliedError naming the item.

import (
	"errors"
	"fmt"

	"mosaic-deploy/internal/catalog/stack/injections"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/injectionfile"
)

// Rebuilder is implemented by every Registry produced by Discover.
type Rebuilder interface {
	// RebuildForStack returns a registry whose built-in modules read their injection content
	// from the layers res resolved.
	RebuildForStack(res injections.Result) (Registry, error)

	// Rebuild returns a registry built from the same options and stack as this one, with every
	// module the ToolMappings hook applies to (built-in and descriptor tiers) constructed again,
	// so the ToolMappings and ModelCatalog hooks run again. External-tier entries are carried
	// over as RebuildForStack carries them.
	Rebuild() (Registry, error)
}

// StackContentDirs returns a content-directory resolver backed by a stack's injections result.
// A harness no layer supplies yields a *injections.NotSuppliedError.
func StackContentDirs(res injections.Result) func(harnessDirName string) (string, error) {
	return func(harnessDirName string) (string, error) {
		r := res.Lookup(harnessDirName)
		if err := r.Err(); err != nil {
			return "", err
		}
		return r.Dir, nil
	}
}

// DiscoverForStack is Discover with the built-in injection content taken from res. Any
// BuiltinContentDir already set in opts is replaced. Every Registry from Discover implements Rebuilder.
func DiscoverForStack(opts Options, res injections.Result) (Registry, error) {
	opts.BuiltinContentDir = StackContentDirs(res)
	opts.injectionLookup = res.Lookup
	return Discover(opts)
}

// RebuildForStack implements Rebuilder.
func (r *registryImpl) RebuildForStack(res injections.Result) (Registry, error) {
	if r.opts == nil {
		return nil, fmt.Errorf("registry carries no discovery options")
	}
	opts := *r.opts
	opts.BuiltinContentDir = StackContentDirs(res)
	opts.injectionLookup = res.Lookup

	entries := make(map[string]harnessEntry, len(r.entries))
	for id, e := range r.entries {
		if e.ref.Tier != domain.TierExternal {
			entries[id] = e
		}
	}
	builtinOpts := BuiltinOptions{MosaicRoot: opts.MosaicRoot, ContentDir: opts.BuiltinContentDir}
	for id, factory := range snapshotBuiltins() {
		old, ok := r.entries[id]
		if ok && (old.ref.Tier == domain.TierBuiltin || old.ref.Tier == domain.TierExternal) {
			entries[id] = constructBuiltin(id, factory, builtinOpts, opts)
		}
	}
	if err := r.addDescriptorsTakingModuleIDs(entries, opts); err != nil {
		return nil, err
	}
	unavailable := r.carryExternals(entries)
	return newRegistry(entries, unavailable, &opts), nil
}

// addDescriptorsTakingModuleIDs adds the descriptor-only harnesses on disk that have the id of a
// usable external module of this registry. Other descriptor-only entries are carried over as is.
func (r *registryImpl) addDescriptorsTakingModuleIDs(entries map[string]harnessEntry, opts Options) error {
	_, yamlPaths, err := scanHarnessFolders(opts.MosaicRoot)
	if err != nil {
		return fmt.Errorf("discover on-disk harnesses: %w", err)
	}
	for _, yamlPath := range yamlPaths {
		id, entry := descriptorEntry(yamlPath, opts)
		if r.entries[id].ref.Tier == domain.TierExternal {
			addDescriptorEntry(entries, id, entry)
		}
	}
	return nil
}

// Rebuild implements Rebuilder.
//
// The built-in and descriptor tiers are constructed anew, so the hooks see the current
// configuration. Entries of the external tier are taken over from this registry, keeping their
// running subprocesses; no module is started.
func (r *registryImpl) Rebuild() (Registry, error) {
	if r.opts == nil {
		return nil, fmt.Errorf("registry carries no discovery options")
	}
	entries, _, err := discoverInProcess(*r.opts)
	if err != nil {
		return nil, err
	}
	unavailable := r.carryExternals(entries)
	return newRegistry(entries, unavailable, r.opts), nil
}

// carryExternals adds the usable external modules of this registry to entries and returns the
// entries of the unavailable ones. A module whose id is now used in entries is closed and
// becomes unavailable.
func (r *registryImpl) carryExternals(entries map[string]harnessEntry) []domain.HarnessRef {
	unavailable := append([]domain.HarnessRef(nil), r.unavailable...)
	for id, e := range r.entries {
		if e.ref.Tier != domain.TierExternal {
			continue
		}
		if holder, taken := entries[id]; taken {
			unavailable = append(unavailable, refuseModule(e.mod, takenReason(id, holder.ref)))
			continue
		}
		entries[id] = e
	}
	return unavailable
}

// constructBuiltin runs one built-in factory and applies the ToolMappings then the ModelCatalog
// hook to the module. A factory failure yields a listed entry that is not usable and keeps the
// cause for Resolve.
func constructBuiltin(id string, factory BuiltinFactory, builtinOpts BuiltinOptions, opts Options) harnessEntry {
	builtinOpts, askedDir := recordAskedDir(builtinOpts)
	mod, err := factory(builtinOpts)
	if err != nil {
		err = attributeInjectionLoadError(err, *askedDir, opts)
		return harnessEntry{
			ref: domain.HarnessRef{
				ID:             id,
				Tier:           domain.TierBuiltin,
				Usable:         false,
				UnusableReason: fmt.Sprintf("failed to initialise built-in: %v", err),
			},
			err:          err,
			injectionDir: *askedDir,
		}
	}
	// The hooks wrap the module with descriptor copies so the original descriptor is not mutated.
	wrapped := applyToolMappingsHook(id, mod, opts.ToolMappings)
	wrapped = applyModelCatalogHook(id, wrapped, opts.ModelCatalog)
	return harnessEntry{ref: wrapped.Ref(), mod: wrapped, injectionDir: *askedDir}
}

// attributeInjectionLoadError wraps a factory error carrying an injection file load failure with
// the layer supplying the harness directory the built-in asked for. Without a stack-backed
// resolver, a layer-less or unrelated error, err is returned unchanged.
func attributeInjectionLoadError(err error, askedDir string, opts Options) error {
	var loadErr *injectionfile.LoadError
	if opts.injectionLookup == nil || askedDir == "" || !errors.As(err, &loadErr) {
		return err
	}
	res := opts.injectionLookup(askedDir)
	if !res.Supplied {
		return err
	}
	return &InjectionLoadError{Resolution: res, Err: err}
}

// unusableError is the Resolve error for an entry with no module. A built-in construction
// failure is wrapped so errors.Is and errors.As reach its cause.
func (e harnessEntry) unusableError(id string) error {
	if e.err != nil {
		return fmt.Errorf("harness %q is not usable: failed to initialise built-in: %w", id, e.err)
	}
	return fmt.Errorf("harness %q is not usable: %s", id, e.ref.UnusableReason)
}
