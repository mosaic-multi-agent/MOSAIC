package pricing

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
	"mosaic-log-analyzer/internal/domain"
)

// putAt persists one model entry to the pricing YAML file at path.
//
// If the file does not exist it is created, including any missing parent
// directories, and the built-in template documentation is written ahead of the
// entries. If the file exists the entry is added or the existing entry for
// that model is replaced; all other entries are preserved.
//
// A non-nil shared states the cache-write settings to add to the entry's provider
// section.
//
// Comment preservation: leading comments in the existing file (lines before the
// first non-comment, non-blank content) are written back to the head of the file
// so user annotations and the shipped file's documentation survive a round-trip.
func (s *Store) putAt(path string, entry domain.ModelPricing, shared *statedCacheWrites) error {
	var file pricingFileYAML
	var headerComments string

	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		if !os.IsNotExist(readErr) {
			return fmt.Errorf("read pricing file: %w", readErr)
		}
		// File absent: start with the built-in template and an empty models map.
		headerComments = pricingTemplate
		file.Models = make(map[string]modelEntryYAML)
	} else {
		// Extract comment lines that precede the first non-comment content so they
		// can be prepended to the rewritten file.
		headerComments = extractHeaderComments(string(raw))

		if parseErr := yaml.Unmarshal(raw, &file); parseErr != nil {
			return fmt.Errorf("parse pricing file: %w", parseErr)
		}
		if file.Models == nil {
			file.Models = make(map[string]modelEntryYAML)
		}
		keys, keysErr := writtenKeys(raw)
		if keysErr != nil {
			return fmt.Errorf("parse pricing file: %w", keysErr)
		}
		file.keepRateKeys(keys)
	}

	// Add or replace the entry in its provider section, or in top-level models
	// when it carries no provider.
	file.set(entry)
	if shared != nil {
		file.state(entry.Provider, *shared)
	}

	// Marshal the updated models map back to YAML.
	data, err := yaml.Marshal(&file)
	if err != nil {
		return fmt.Errorf("marshal pricing: %w", err)
	}

	// Reconstruct the file: preserved header comments then the marshaled YAML.
	var buf bytes.Buffer
	if headerComments != "" {
		buf.WriteString(headerComments)
	}
	buf.Write(data)

	// Ensure the parent directory exists before writing.
	if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o755); mkdirErr != nil {
		return fmt.Errorf("create pricing config directory: %w", mkdirErr)
	}

	if writeErr := os.WriteFile(path, buf.Bytes(), 0o644); writeErr != nil {
		return fmt.Errorf("write pricing file: %w", writeErr)
	}

	return nil
}

// set adds or replaces the entry at (provider, model); an entry without a
// provider goes to the top-level models section.
func (f *pricingFileYAML) set(entry domain.ModelPricing) {
	if entry.Provider == "" {
		if f.Models == nil {
			f.Models = make(map[string]modelEntryYAML)
		}
		f.Models[string(entry.Model)] = fromDomain(entry)
		return
	}
	if f.Providers == nil {
		f.Providers = make(map[string]providerYAML)
	}
	section := f.Providers[string(entry.Provider)]
	if section.Models == nil {
		section.Models = make(map[string]modelEntryYAML)
	}
	section.Models[string(entry.Model)] = fromDomain(entry)
	f.Providers[string(entry.Provider)] = section
}

// keepRateKeys gives every rate set that has a cache_write_rates key without a
// value an empty map, so that the key, which decides the entry's form, is written
// again.
func (f *pricingFileYAML) keepRateKeys(keys fileKeys) {
	restore := func(set *RateSetYAML, written map[string]any) {
		if _, ok := written[keyCacheWriteRates]; ok && set.CacheWriteRates == nil {
			set.CacheWriteRates = map[string]string{}
		}
	}
	keep := func(provider string, models map[string]modelEntryYAML) {
		for model, e := range models {
			written := keys.entry(provider, model)
			restore(&e.RateSetYAML, written.standard)
			if e.LongContext != nil {
				restore(&e.LongContext.RateSetYAML, written.longContext)
			}
			models[model] = e
		}
	}
	keep("", f.Models)
	for provider, section := range f.Providers {
		keep(provider, section.Models)
	}
}

// state sets the provider's durations and, when given, its assumed duration.
func (f *pricingFileYAML) state(provider domain.ProviderID, w statedCacheWrites) {
	section := f.Providers[string(provider)]
	section.CacheWriteDurations = make([]string, len(w.durations))
	for i, d := range w.durations {
		section.CacheWriteDurations[i] = string(d)
	}
	if w.assumed != "" {
		section.AssumedDuration = string(w.assumed)
	}
	f.Providers[string(provider)] = section
}

// durationsToShare returns the cache-write settings a save of entry at level must
// add to the written file, or nil when none. An own-durations entry saved for all
// projects needs its provider's durations in the global file: when that file
// states none, the durations in effect here are copied to it, with the assumed
// duration in effect unless the global file already states one.
func (s *Store) durationsToShare(level domain.ConfigLevel, entry domain.ModelPricing) (*statedCacheWrites, error) {
	if level != domain.LevelGlobal || !entry.UsesOwnDurations() {
		return nil, nil
	}
	global, err := loadFile(s.globalPath(), domain.LevelGlobal)
	if err != nil {
		return nil, err
	}
	stated := global.cacheWrites[entry.Provider]
	if len(stated.durations) > 0 {
		return nil, nil
	}
	project, err := loadFile(s.path, domain.LevelProject)
	if err != nil {
		return nil, err
	}
	merged := mergeCacheWrites(global, project, s.globalPath(), s.path)[entry.Provider]
	if len(merged.durations) == 0 {
		return nil, nil
	}
	shared := &statedCacheWrites{durations: merged.durations}
	if stated.assumed == "" && slices.Contains(merged.durations, merged.assumed) {
		shared.assumed = merged.assumed
	}
	return shared, nil
}

// extractHeaderComments returns the leading comment and blank lines from a YAML
// file's raw content. Extraction stops at the first non-comment, non-blank line.
// The returned string ends with a newline when non-empty.
func extractHeaderComments(content string) string {
	var sb strings.Builder
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			sb.WriteString(line)
			sb.WriteString("\n")
		} else {
			break
		}
	}
	return sb.String()
}

// Put persists one model entry to the file of level and returns the file written.
func (s *Store) Put(_ context.Context, level domain.ConfigLevel, entry domain.ModelPricing) (domain.ConfigFile, error) {
	path, err := s.targetPath(level)
	if err != nil {
		return domain.ConfigFile{}, err
	}
	shared, err := s.durationsToShare(level, entry)
	if err != nil {
		return domain.ConfigFile{}, err
	}
	if err := s.putAt(path, entry, shared); err != nil {
		return domain.ConfigFile{}, err
	}
	return domain.ConfigFile{Level: level, Path: path, Exists: true}, nil
}

// targetPath resolves the file a save at level writes.
func (s *Store) targetPath(level domain.ConfigLevel) (string, error) {
	switch level {
	case domain.LevelProject:
		return s.path, nil
	case domain.LevelGlobal:
		if p := s.globalPath(); p != "" {
			return p, nil
		}
		return "", fmt.Errorf("%w: global pricing file: user config folder not found", domain.ErrConfigLevelUnavailable)
	default:
		return "", fmt.Errorf("%w: %s", domain.ErrInvalidConfigLevel, level)
	}
}
