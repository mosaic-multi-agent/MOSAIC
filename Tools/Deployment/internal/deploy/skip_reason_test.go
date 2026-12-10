package deploy_test

// skip_reason_test.go covers how the executor reports why an item ended skipped.
//
// Verified behaviours:
//   - A skipped conflict whose plan item carries a SkipReason gets that reason in its action
//     record (Reason) and as the Detail of its "Skipped files" gap, in real runs and dry runs.
//   - A skipped conflict without a SkipReason gets a neutral fallback reason, never empty, that
//     claims neither a user choice nor a local modification; record Reason and gap Detail are
//     the same text.
//   - The skip reason does not change the outcome logic: any skipped record gives
//     completed-with-skips.
//   - An unchanged item with an on-disk file is not written, backed up or removed.

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
)

const skipReasonText = "not deployed: the existing file at the target path could not be read/parsed"

// executeSkipped runs one conflict item decided as skip and returns the result and the spies.
func executeSkipped(t *testing.T, reason string, dry bool) (deploy.ExecResult, *spyLogger, *spyCollector) {
	t.Helper()
	workspace := t.TempDir()
	target := "agents/runner.md"
	writeExisting(t, workspace, target, []byte("# existing content"))
	item := newConflictItem("runner", target)
	item.SkipReason = reason
	log, collector := newSpyLogger(), newSpyCollector()
	req := deploy.ExecRequest{
		Plan:       newPlan(workspace, item),
		MosaicRoot: t.TempDir(),
		Content:    fixedContent([]byte("# new content")),
		Conflicts:  map[string]domain.ConflictDecision{target: domain.DecisionSkip},
		DryRun:     dry,
	}

	result, err := deploy.NewExecutor(manifest.NewStore(), log, collector).Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return result, log, collector
}

func skippedRecord(t *testing.T, result deploy.ExecResult) domain.ActionRecord {
	t.Helper()
	for _, ar := range result.Actions {
		if ar.Taken == domain.TakenSkipped {
			return ar
		}
	}
	t.Fatalf("no skipped record in %+v", result.Actions)
	return domain.ActionRecord{}
}

func skippedGap(t *testing.T, c *spyCollector) domain.Gap {
	t.Helper()
	for _, g := range c.gaps {
		if g.Kind == domain.GapSkippedFile {
			return g
		}
	}
	t.Fatalf("no skipped-file gap in %+v", c.gaps)
	return domain.Gap{}
}

func TestSkipReason_SkippedItemWithReason_RecordAndLogCarryIt(t *testing.T) {
	for _, dry := range []bool{false, true} {
		name := "real-run"
		if dry {
			name = "dry-run"
		}
		t.Run(name, func(t *testing.T) {
			result, log, _ := executeSkipped(t, skipReasonText, dry)

			if got := skippedRecord(t, result).Reason; got != skipReasonText {
				t.Errorf("record Reason = %q, want %q", got, skipReasonText)
			}
			var logged []domain.ActionRecord
			for _, ar := range log.actions {
				if ar.Taken == domain.TakenSkipped {
					logged = append(logged, ar)
				}
			}
			if len(logged) != 1 || logged[0].Reason != skipReasonText {
				t.Errorf("logger got skipped records %+v, want one with the reason", logged)
			}
		})
	}
}

func TestSkipReason_SkippedItemWithReason_GapDetailIsTheReason(t *testing.T) {
	for _, dry := range []bool{false, true} {
		name := "real-run"
		if dry {
			name = "dry-run"
		}
		t.Run(name, func(t *testing.T) {
			_, _, collector := executeSkipped(t, skipReasonText, dry)

			if got := skippedGap(t, collector).Detail; got != skipReasonText {
				t.Errorf("gap Detail = %q, want the skip reason %q", got, skipReasonText)
			}
		})
	}
}

func TestSkipReason_SkippedItemWithoutReason_RecordAndGapCarryTheSameNeutralFallback(t *testing.T) {
	for _, dry := range []bool{false, true} {
		name := "real-run"
		if dry {
			name = "dry-run"
		}
		t.Run(name, func(t *testing.T) {
			result, _, collector := executeSkipped(t, "", dry)

			reason := skippedRecord(t, result).Reason
			if !strings.Contains(reason, "no skip reason was recorded") {
				t.Errorf("record Reason = %q, want the neutral fallback saying no skip reason was recorded", reason)
			}
			for _, claim := range []string{"chose", "locally modified"} {
				if strings.Contains(reason, claim) {
					t.Errorf("record Reason = %q, must not contain %q: nothing is known about the skip", reason, claim)
				}
			}
			if got := skippedGap(t, collector).Detail; got != reason {
				t.Errorf("gap Detail = %q, want the record Reason %q so the TODO entry is not duplicated", got, reason)
			}
		})
	}
}

func TestSkipReason_AnySkippedRecord_GivesCompletedWithSkips(t *testing.T) {
	for _, reason := range []string{"", skipReasonText} {
		_, log, _ := executeSkipped(t, reason, false)

		if len(log.ends) != 1 || log.ends[0] != domain.OutcomeCompletedWithGaps {
			t.Errorf("reason %q: logged outcomes = %v, want [%q]", reason, log.ends, domain.OutcomeCompletedWithGaps)
		}
	}
}

func TestSkipReason_UnchangedItem_IsNotWrittenAndHasNoReason(t *testing.T) {
	workspace := t.TempDir()
	target := "agents/kept.md"
	existing := []byte("# kept content")
	writeExisting(t, workspace, target, existing)
	item := newAgentItem("kept", target, domain.ActionUnchanged)
	item.Reasons = []string{"already deployed; workflow update leaves it as it is"}
	req := deploy.ExecRequest{
		Plan:       newPlan(workspace, item),
		MosaicRoot: t.TempDir(),
		Content:    fixedContent([]byte("# different content that must not be written")),
	}

	log := newSpyLogger()
	result, err := deploy.NewExecutor(manifest.NewStore(), log, newSpyCollector()).Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := readFile(t, filepath.Join(workspace, target)); !bytes.Equal(got, existing) {
		t.Errorf("unchanged item was written: %q", got)
	}
	if len(result.Actions) != 1 || result.Actions[0].Taken != domain.TakenUnchanged || result.Actions[0].Reason != "" {
		t.Errorf("actions = %+v, want one unchanged record without a Reason", result.Actions)
	}
	if len(log.ends) != 1 || log.ends[0] != domain.OutcomeSuccess {
		t.Errorf("logged outcomes = %v, want [%q] for a run with only unchanged items", log.ends, domain.OutcomeSuccess)
	}
}
