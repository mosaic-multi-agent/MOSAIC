package findingsfile_test

// Display names in the findings file: an entry whose run has a name carries the
// additional key "display_name"; every other entry keeps exactly its seven keys.

import (
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

const nameOfRunA = "nightly build \"v2\" \u00e9"

// runANamed names run A only. The other entries are what a caller must not be
// able to attach a name to: the empty ID, the bucket's label and, for run B, an
// empty (removed) name.
func runANamed() domain.RunNames {
	return domain.RunNames{
		runA:                               nameOfRunA,
		runB:                               "",
		"":                                 "no run",
		domain.UnattributableRun().Label(): "bucket",
	}
}

func TestWriteFindings_NamedRunEntriesCarryTheDisplayNameBesideTheRunID(t *testing.T) {
	doc := readDoc(t, writeNamedDoc(t, mixedFindings(), runANamed()))

	named := 0
	for _, e := range doc.Findings {
		if e["run_id"] != runA {
			continue
		}
		named++
		if e["display_name"] != nameOfRunA {
			t.Errorf("display_name = %v, want %q: %v", e["display_name"], nameOfRunA, e)
		}
		if len(e) != len(sevenKeys)+1 {
			t.Errorf("named entry has %d keys, want the seven plus display_name: %v", len(e), e)
		}
	}
	if named != 2 {
		t.Fatalf("entries of run A = %d, want 2", named)
	}
}

func TestWriteFindings_OtherEntriesKeepExactlyTheSevenKeys(t *testing.T) {
	doc := readDoc(t, writeNamedDoc(t, mixedFindings(), runANamed()))

	for _, e := range doc.Findings {
		if e["run_id"] == runA {
			continue
		}
		if len(e) != len(sevenKeys) {
			t.Errorf("entry of an unnamed run, no run or the bucket has keys %v", e)
		}
		for _, key := range sevenKeys {
			if _, ok := e[key]; !ok {
				t.Errorf("entry lacks %q: %v", key, e)
			}
		}
	}
}

func TestWriteFindings_NamesChangeNothingButTheDisplayNameKey(t *testing.T) {
	plain := readDoc(t, writeDoc(t, mixedFindings()))
	named := readDoc(t, writeNamedDoc(t, mixedFindings(), runANamed()))

	for _, e := range named.Findings {
		delete(e, "display_name")
	}
	if !reflect.DeepEqual(named.Findings, plain.Findings) {
		t.Errorf("findings without display_name = %v, want %v", named.Findings, plain.Findings)
	}
	if !reflect.DeepEqual(named.Counts, plain.Counts) {
		t.Errorf("counts = %v, want %v", named.Counts, plain.Counts)
	}
}
