package registry

// discover_disk.go assembles a registry: the built-ins, the harness folders on disk and, from
// external_entries.go, the external modules found among them.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/descriptor"
)

// Discover aggregates registered built-ins, descriptor-only harnesses found on disk under
// <opts.MosaicRoot>/MosaicDeploy/harnesses/, and external modules found in the same tree.
//
// A folder with the module executable is an external harness and nothing else in it is read; a
// folder without one is a descriptor-only harness when it has a harness.yaml.
//
// A descriptor-only harness overrides a built-in with the same id, so a shipped harness can be
// patched without a rebuild. An external module never overrides another harness: a module whose
// id is already used is refused. External modules are started only with opts.AllowExternal, and
// a module that cannot be used never makes Discover fail.
func Discover(opts Options) (Registry, error) {
	entries, execPaths, err := discoverInProcess(opts)
	if err != nil {
		return nil, err
	}
	started, unavailable := startModules(execPaths, opts.AllowExternal)
	unavailable = append(unavailable, addModules(entries, started)...)
	return newRegistry(entries, unavailable, &opts), nil
}

// discoverInProcess constructs the built-in and descriptor-only harnesses, by id, and returns
// the module executables found on disk, in folder name order, without starting them.
func discoverInProcess(opts Options) (map[string]harnessEntry, []string, error) {
	execPaths, yamlPaths, err := scanHarnessFolders(opts.MosaicRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("discover on-disk harnesses: %w", err)
	}

	entries := make(map[string]harnessEntry)
	builtinOpts := BuiltinOptions{MosaicRoot: opts.MosaicRoot, ContentDir: opts.builtinContentDirs()}
	for id, factory := range snapshotBuiltins() {
		entries[id] = constructBuiltin(id, factory, builtinOpts, opts)
	}
	for _, yamlPath := range yamlPaths {
		id, entry := descriptorEntry(yamlPath, opts)
		addDescriptorEntry(entries, id, entry)
	}
	return entries, execPaths, nil
}

// snapshotBuiltins copies the package-level built-in registry, so concurrent Register calls do
// not interfere with a discovery that is in progress.
func snapshotBuiltins() map[string]BuiltinFactory {
	builtinMu.RLock()
	defer builtinMu.RUnlock()
	factories := make(map[string]BuiltinFactory, len(builtinFactories))
	for id, f := range builtinFactories {
		factories[id] = f
	}
	return factories
}

// addDescriptorEntry puts a descriptor-only entry into entries. It replaces a built-in; between
// two descriptor-only harnesses with one id the first stays.
func addDescriptorEntry(entries map[string]harnessEntry, id string, entry harnessEntry) {
	if existing, ok := entries[id]; ok && existing.ref.Tier != domain.TierBuiltin {
		return
	}
	entries[id] = entry
}

// descriptorEntry loads one descriptor-only harness. A harness that cannot be loaded is listed
// as not usable with the cause; its id is then the folder name.
func descriptorEntry(yamlPath string, opts Options) (string, harnessEntry) {
	desc, err := descriptor.Load(yamlPath)
	if err != nil {
		id := filepath.Base(filepath.Dir(yamlPath))
		return id, harnessEntry{ref: domain.HarnessRef{
			ID:             id,
			Tier:           domain.TierDescriptor,
			SourcePath:     yamlPath,
			UnusableReason: err.Error(),
		}}
	}

	// Injection content comes from HarnessInjections.md and HarnessInjectionsOrchestrator.md in
	// the same directory. Absence of either file means no injections of that kind.
	tierInj, tierErr := loadTierInjections(yamlPath)
	desc.InjectionsVersion = tierInj.sharedVersion
	desc.OrchestratorInjectionsVersion = tierInj.orchVersion
	ref := domain.HarnessRef{
		ID:                 desc.ID,
		DisplayName:        desc.DisplayName,
		Tier:               domain.TierDescriptor,
		SourcePath:         yamlPath,
		Usable:             true,
		ExperimentalReason: desc.ExperimentalReason,
	}
	if tierErr != nil {
		ref.Usable = false
		ref.UnusableReason = tierErr.Error()
		return desc.ID, harnessEntry{ref: ref}
	}

	mod := newRuntimeModule(ref, desc, tierInj.shared, tierInj.orch)
	wrapped := applyToolMappingsHook(desc.ID, mod, opts.ToolMappings)
	wrapped = applyModelCatalogHook(desc.ID, wrapped, opts.ModelCatalog)
	return desc.ID, harnessEntry{ref: ref, mod: wrapped}
}

// scanHarnessFolders reads every immediate subdirectory of the harnesses directory under
// mosaicRoot, in name order. It returns the module executable of each folder that has one, and
// the harness.yaml path of each other folder that has one. An absent directory is not an error.
func scanHarnessFolders(mosaicRoot string) (execPaths, yamlPaths []string, err error) {
	harnessesDir := filepath.Join(mosaicRoot, "MosaicDeploy", "harnesses")
	dirEntries, err := os.ReadDir(harnessesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("read directory %s: %w", harnessesDir, err)
	}

	for _, de := range dirEntries {
		if !de.IsDir() {
			continue
		}
		dir := filepath.Join(harnessesDir, de.Name())
		if execPath := findExecutable(dir); execPath != "" {
			execPaths = append(execPaths, execPath)
			continue
		}
		yamlPath := filepath.Join(dir, "harness.yaml")
		if _, statErr := os.Stat(yamlPath); statErr == nil {
			yamlPaths = append(yamlPaths, yamlPath)
		}
	}
	return execPaths, yamlPaths, nil
}

// findExecutable returns the path to the harness executable if one is present in dir,
// or an empty string. Detection is platform-specific:
//   - Windows: harness-exec.exe (compiled Go) or harness-exec.bat (scripted stub)
//   - Other:   harness-exec (Unix executable, mode 0o755)
func findExecutable(dir string) string {
	names := []string{"harness-exec"}
	if runtime.GOOS == "windows" {
		names = []string{"harness-exec.exe", "harness-exec.bat"}
	}
	for _, name := range names {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
