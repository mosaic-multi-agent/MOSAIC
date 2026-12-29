package domain

import "sort"

// FindingKind classifies why data was skipped, missing or suspect.
type FindingKind string

const (
	FindingMalformedLine       FindingKind = "malformed_line"
	FindingTruncatedLine       FindingKind = "truncated_line"
	FindingUnreadableFile      FindingKind = "unreadable_file"
	FindingUnknownSchema       FindingKind = "unknown_schema_version"
	FindingUnrecognisedHarness FindingKind = "unrecognised_harness"
	FindingMissingTokenUsage   FindingKind = "missing_token_usage"
	FindingMissingModel        FindingKind = "missing_model"
	FindingUnidentifiedEvent   FindingKind = "unidentified_event"
	FindingUnrecognisedFolder  FindingKind = "unrecognised_folder"
	FindingMissingEventFile    FindingKind = "missing_event_file"
	FindingInvalidPricingEntry FindingKind = "invalid_pricing_entry"

	// FindingInvalidSettingsEntry reports an invalid settings-file entry; its
	// default applied. Warning severity; NOT a data-loss kind.
	FindingInvalidSettingsEntry FindingKind = "invalid_settings_entry"

	// FindingCrossStreamRecord reports a usage_record whose record_id was
	// observed on more than one stream within a single run, violating the
	// format's single-stream invariant. The data is suspect, not partial:
	// this kind is deliberately NOT a member of dataLossKinds.
	FindingCrossStreamRecord FindingKind = "cross_stream_record"

	// FindingInvalidCacheTierSplit reports a token_usage block whose cache-write
	// tier fields were present but inconsistent; the split was ignored. Warning
	// severity; NOT a data-loss kind.
	FindingInvalidCacheTierSplit FindingKind = "invalid_cache_tier_split"

	// FindingCompactionMismatch reports that an actor's logged and detected
	// compactions disagree: a context drop with no logged compaction near it, a
	// logged compaction with no drop near it, or a compaction logged on the
	// orchestrator stream that matches a subagent's drop. Run and Actor are set.
	// Warning severity; NOT a data-loss kind.
	FindingCompactionMismatch FindingKind = "compaction_mismatch"

	// FindingAssumedDurationMissing reports a provider whose assumed cache-write
	// duration is missing or not one of its durations. Warning severity; NOT a
	// data-loss kind.
	FindingAssumedDurationMissing FindingKind = "assumed_cache_write_duration_missing"

	// FindingOldFormCacheWritePrice reports an old-form price entry in use for a
	// provider with its own durations. Warning severity; NOT a data-loss kind.
	FindingOldFormCacheWritePrice FindingKind = "old_form_cache_write_price"

	// FindingUndeclaredDuration reports rates for durations the provider does not
	// state. Warning severity; NOT a data-loss kind.
	FindingUndeclaredDuration FindingKind = "undeclared_cache_write_duration"

	// FindingMissingCacheWriteRate reports cache writes of a duration for which
	// the model's price entry has no rate. Warning severity; NOT a data-loss
	// kind.
	FindingMissingCacheWriteRate FindingKind = "missing_cache_write_rate"
)

// FindingSeverity lets a frontend decide prominence without parsing kinds.
type FindingSeverity uint8

const (
	SeverityInfo FindingSeverity = iota
	SeverityWarning
)

// Finding records something the tool could not use, so incompleteness is always
// communicable rather than merely survivable.
type Finding struct {
	Kind     FindingKind
	Severity FindingSeverity
	Path     string // file or directory, "" when not file-scoped
	Line     int    // 1-based; 0 when not line-scoped
	Run      RunRef
	Actor    ActorRef
	Detail   string // short human-readable explanation, no payload content
}

// QualitySummary is the report-level rollup a frontend renders.
type QualitySummary struct {
	Findings []Finding // deterministically sorted by Path, then Line, then Kind
	Counts   map[FindingKind]int
}

// IsClean reports whether there are no findings.
func (q QualitySummary) IsClean() bool { return len(q.Findings) == 0 }

// dataLossKinds is the set of finding kinds that indicate the underlying data
// is known to be partial (i.e. events were irrecoverably lost).
var dataLossKinds = map[FindingKind]bool{
	FindingMalformedLine:      true,
	FindingTruncatedLine:      true,
	FindingUnreadableFile:     true,
	FindingMissingEventFile:   true,
	FindingUnrecognisedFolder: true,

	// Digest files skipped at load time.
	FindingInvalidDigest:            true,
	FindingUnsupportedDigestVersion: true,

	// An adapter reported a transcript with assistant turns and no readable usage.
	FindingTranscriptFormatChanged: true,
}

// Incomplete reports whether the data behind the report is known to be partial.
func (q QualitySummary) Incomplete() bool {
	for _, f := range q.Findings {
		if dataLossKinds[f.Kind] {
			return true
		}
	}
	return false
}

// NewQualitySummary builds a QualitySummary from a slice of findings.
// Findings are sorted deterministically by Path, then Line, then Kind.
func NewQualitySummary(findings []Finding) QualitySummary {
	if len(findings) == 0 {
		return QualitySummary{}
	}

	// Copy the slice so callers cannot mutate the original.
	sorted := make([]Finding, len(findings))
	copy(sorted, findings)

	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return string(a.Kind) < string(b.Kind)
	})

	counts := make(map[FindingKind]int, len(sorted))
	for _, f := range sorted {
		counts[f.Kind]++
	}

	return QualitySummary{
		Findings: sorted,
		Counts:   counts,
	}
}
