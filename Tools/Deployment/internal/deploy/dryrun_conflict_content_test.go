package deploy_test

// dryrun_conflict_content_test.go specifies which items a dry run builds content for: exactly the
// items the real run would write (create, update, and conflict files decided overwrite or
// backup-then-overwrite), never a conflict file decided skip. Content building is where the
// app records content warnings (region gaps), so a dry run then reports the same content
// warnings as the real run on the same plan, while still writing nothing to the workspace.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
)

const (
	conflictOverwritePath = "agents/overwrite.md"
	conflictBackupPath    = "agents/backup.md"
	conflictSkipPath      = "agents/skip.md"
	createPath            = "agents/fresh.md"
)

var conflictOriginal = []byte("# locally modified content")

// contentRecorder is a Content function that records every item it builds and, like the app's
// content builder, records a content warning (a role-forbidden-region gap) for each.
type contentRecorder struct {
	built    []string
	warnings *spyCollector
	failFor  string
}

func newContentRecorder() *contentRecorder {
	return &contentRecorder{warnings: newSpyCollector()}
}

func (r *contentRecorder) content(item domain.PlanItem) ([]byte, error) {
	r.built = append(r.built, item.TargetPath)
	r.warnings.AddGap(domain.Gap{Kind: domain.GapRoleForbiddenRegion, Owner: item.Ref.Key,
		Detail: "agent " + item.Ref.Key + " [role-forbidden-region]: region not allowed"})
	if item.TargetPath == r.failFor {
		return nil, errors.New("content build failed")
	}
	return []byte("# new content for " + item.Ref.Key), nil
}

func (r *contentRecorder) builtSet() []string {
	out := append([]string(nil), r.built...)
	sort.Strings(out)
	return out
}

func (r *contentRecorder) warningDetails() []string {
	var out []string
	for _, g := range r.warnings.gaps {
		out = append(out, g.Detail)
	}
	sort.Strings(out)
	return out
}

// newConflictWorkspace returns a fresh workspace holding the three locally modified conflict files.
func newConflictWorkspace(t *testing.T) string {
	t.Helper()
	workspace := t.TempDir()
	for _, p := range []string{conflictOverwritePath, conflictBackupPath, conflictSkipPath} {
		writeExisting(t, workspace, p, conflictOriginal)
	}
	return workspace
}

// conflictDecisionRequest builds a request over one create item and three conflict items decided
// overwrite, backup-then-overwrite and skip.
func conflictDecisionRequest(t *testing.T, workspace string, rec *contentRecorder, dry bool) deploy.ExecRequest {
	t.Helper()
	return deploy.ExecRequest{
		Plan: newPlan(workspace,
			newAgentItem("fresh", createPath, domain.ActionCreate),
			newConflictItem("overwrite", conflictOverwritePath),
			newConflictItem("backup", conflictBackupPath),
			newConflictItem("skip", conflictSkipPath),
		),
		MosaicRoot: t.TempDir(),
		Content:    rec.content,
		Conflicts: map[string]domain.ConflictDecision{
			conflictOverwritePath: domain.DecisionOverwrite,
			conflictBackupPath:    domain.DecisionBackupThenOverwrite,
			conflictSkipPath:      domain.DecisionSkip,
		},
		DryRun: dry,
	}
}

// executeConflictDecisions runs the conflict request in a fresh workspace and returns the
// recorder, the result and the workspace.
func executeConflictDecisions(t *testing.T, dry bool) (*contentRecorder, deploy.ExecResult, string) {
	t.Helper()
	workspace := newConflictWorkspace(t)
	rec := newContentRecorder()
	req := conflictDecisionRequest(t, workspace, rec, dry)

	result, err := deploy.NewExecutor(manifest.NewStore(), newSpyLogger(), newSpyCollector()).Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Execute (dry=%v): %v", dry, err)
	}
	return rec, result, workspace
}

func TestDryRunConflictContent_BuildsContentForOverwriteAndBackupNotSkip(t *testing.T) {
	rec, _, _ := executeConflictDecisions(t, true)

	want := []string{conflictBackupPath, createPath, conflictOverwritePath}
	sort.Strings(want)
	if got := rec.builtSet(); !reflect.DeepEqual(got, want) {
		t.Errorf("dry run built content for %v, want %v (never the skipped conflict file)", got, want)
	}
}

func TestDryRunConflictContent_BuildsSameItemsAsRealRun(t *testing.T) {
	realRec, _, _ := executeConflictDecisions(t, false)
	dryRec, _, _ := executeConflictDecisions(t, true)

	if got, want := dryRec.builtSet(), realRec.builtSet(); !reflect.DeepEqual(got, want) {
		t.Errorf("dry run built content for %v, real run for %v; want the same items", got, want)
	}
}

func TestDryRunConflictContent_ContentWarningsMatchRealRun(t *testing.T) {
	realRec, _, _ := executeConflictDecisions(t, false)
	dryRec, _, _ := executeConflictDecisions(t, true)

	if got, want := dryRec.warningDetails(), realRec.warningDetails(); !reflect.DeepEqual(got, want) {
		t.Errorf("dry-run content warnings = %q, real run = %q; want the same set", got, want)
	}
}

func TestDryRunConflictContent_SkipOnly_BuildsNoContentInEitherRun(t *testing.T) {
	for _, dry := range []bool{false, true} {
		workspace := newConflictWorkspace(t)
		rec := newContentRecorder()
		req := deploy.ExecRequest{
			Plan:       newPlan(workspace, newConflictItem("skip", conflictSkipPath)),
			MosaicRoot: t.TempDir(),
			Content:    rec.content,
			Conflicts:  map[string]domain.ConflictDecision{conflictSkipPath: domain.DecisionSkip},
			DryRun:     dry,
		}

		if _, err := deploy.NewExecutor(manifest.NewStore(), newSpyLogger(), newSpyCollector()).Execute(context.Background(), req); err != nil {
			t.Fatalf("Execute (dry=%v): %v", dry, err)
		}

		if len(rec.built) != 0 || len(rec.warnings.gaps) != 0 {
			t.Errorf("dry=%v: skipped conflict file got content %v and warnings %d, want none", dry, rec.built, len(rec.warnings.gaps))
		}
	}
}

func TestDryRunConflictContent_WritesNothingToWorkspace(t *testing.T) {
	_, _, workspace := executeConflictDecisions(t, true)

	for _, p := range []string{conflictOverwritePath, conflictBackupPath, conflictSkipPath} {
		if got := readFile(t, filepath.Join(workspace, p)); !bytes.Equal(got, conflictOriginal) {
			t.Errorf("dry run changed %s: %q", p, got)
		}
	}
	if fileExistsAt(t, filepath.Join(workspace, createPath)) {
		t.Errorf("dry run created %s", createPath)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".mosaic")); !os.IsNotExist(err) {
		t.Errorf("dry run created the .mosaic directory (backup, manifest or TODO file); stat err = %v", err)
	}
	entries, err := os.ReadDir(workspace)
	if err != nil {
		t.Fatalf("ReadDir workspace: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "agents" {
		t.Errorf("dry run left extra entries in the workspace: %v", entries)
	}
}

func TestDryRunConflictContent_ContentErrorOnOverwriteItem_IsNotAFailure(t *testing.T) {
	workspace := newConflictWorkspace(t)
	rec := newContentRecorder()
	rec.failFor = conflictOverwritePath
	req := conflictDecisionRequest(t, workspace, rec, true)

	result, err := deploy.NewExecutor(manifest.NewStore(), newSpyLogger(), newSpyCollector()).Execute(context.Background(), req)

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, ar := range result.Actions {
		if ar.Taken == domain.TakenFailed {
			t.Errorf("dry run recorded a failed action for %s; a dry run records no failures", ar.TargetPath)
		}
	}
}
