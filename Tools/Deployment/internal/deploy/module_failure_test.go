package deploy_test

// module_failure_test.go specifies that, given a module failure check, Execute obtains all
// content before its first change and changes nothing when a module request failed.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-deploy/internal/deploy"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/manifest"
)

var errContentRequest = errors.New("harness module request failed: MODULE_FAILURE_MARKER")

// contentRun is a run with a create, an update, a backed-up conflict, a removal and, last,
// another create. Content fails for the keys in failFor.
type contentRun struct {
	workspace, mosaicRoot string
	before                map[string]string
	requested             []string
	changedDuringRequests bool
	failure               error
	failFor               map[string]bool
	moduleFails           bool
}

func newTestContentRun(t *testing.T) *contentRun {
	t.Helper()
	r := &contentRun{workspace: t.TempDir(), mosaicRoot: t.TempDir(), failFor: map[string]bool{}}
	for _, name := range []string{"update.md", "local.md", "removed.md", "same.md", "kept.md"} {
		path := filepath.Join(r.workspace, "agents", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte("old "+name), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	r.before = treeOf(t, r.workspace)
	return r
}

func (r *contentRun) request(t *testing.T) deploy.ExecRequest {
	t.Helper()
	p := newPlan(r.workspace,
		newAgentItem("first", "agents/first.md", domain.ActionCreate),
		newAgentItem("update", "agents/update.md", domain.ActionUpdate),
		newConflictItem("local", "agents/local.md"),
		newAgentItem("same", "agents/same.md", domain.ActionUnchanged),
		newConflictItem("kept", "agents/kept.md"),
		newAgentItem("last", "agents/last.md", domain.ActionCreate),
	)
	p.Removals = []domain.Removal{{
		Ref:  domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "removed"},
		Path: "agents/removed.md", DropEntry: true, Reason: "renamed",
	}}
	return deploy.ExecRequest{
		Plan:       p,
		MosaicRoot: r.mosaicRoot,
		Conflicts: map[string]domain.ConflictDecision{
			"agents/local.md": domain.DecisionBackupThenOverwrite,
			"agents/kept.md":  domain.DecisionSkip,
		},
		Content: func(item domain.PlanItem) ([]byte, error) {
			r.requested = append(r.requested, item.Ref.Key)
			if !reflect.DeepEqual(treeOf(t, r.workspace), r.before) {
				r.changedDuringRequests = true
			}
			if r.failFor[item.Ref.Key] {
				if r.moduleFails {
					r.failure = errContentRequest
				}
				return nil, errContentRequest
			}
			return []byte("new " + item.Ref.Key), nil
		},
		ModuleFailure: func() error { return r.failure },
	}
}

func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		if d.IsDir() {
			out[path] = "<dir>"
			return nil
		}
		data, err := os.ReadFile(path)
		out[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return out
}

func execute(req deploy.ExecRequest) (deploy.ExecResult, error) {
	ex := deploy.NewExecutor(manifest.NewStore(), newSpyLogger(), newSpyCollector())
	return ex.Execute(context.Background(), req)
}

func TestExecute_ModuleFailsOnALateItem_ReturnsFailureAndChangesNothing(t *testing.T) {
	for name, dryRun := range map[string]bool{"real run": false, "dry run": true} {
		t.Run(name, func(t *testing.T) {
			r := newTestContentRun(t)
			r.failFor["last"], r.moduleFails = true, true
			req := r.request(t)
			req.DryRun = dryRun

			result, err := execute(req)

			if !errors.Is(err, errContentRequest) {
				t.Errorf("Execute error = %v, want one wrapping the module's failure", err)
			}
			if !reflect.ValueOf(result).IsZero() {
				t.Errorf("Execute result = %+v, want zero", result)
			}
			if !reflect.DeepEqual(treeOf(t, r.workspace), r.before) {
				t.Error("the workspace was changed")
			}
			if files := treeOf(t, r.mosaicRoot); len(files) != 0 {
				t.Errorf("files were written under the MOSAIC root: %v", files)
			}
		})
	}
}

func TestExecute_ModuleFailureCheckSet_RequestsAllContentOnceBeforeAnyChange(t *testing.T) {
	r := newTestContentRun(t)

	_, err := execute(r.request(t))

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := []string{"first", "update", "local", "last"}
	if !reflect.DeepEqual(r.requested, want) {
		t.Errorf("content requested for %v, want %v", r.requested, want)
	}
	if r.changedDuringRequests {
		t.Error("the workspace was changed before all content had been obtained")
	}
}

func TestExecute_ModuleFailsAndWorkspaceUnwritable_WritesNoFallback(t *testing.T) {
	r := newTestContentRun(t)
	r.failFor["last"], r.moduleFails = true, true
	req := r.request(t)
	req.Plan = newPlan(pathInFile(t), newAgentItem("last", "agents/last.md", domain.ActionCreate))

	_, err := execute(req)

	if !errors.Is(err, errContentRequest) {
		t.Errorf("Execute error = %v, want one wrapping the module's failure", err)
	}
	if files := treeOf(t, r.mosaicRoot); len(files) != 0 {
		t.Errorf("a fallback location was written: %v", files)
	}
}

func TestExecute_ContentFailsWithoutModuleFailure_OtherItemsAreStillWritten(t *testing.T) {
	for name, checked := range map[string]bool{"with a failure check": true, "without one": false} {
		t.Run(name, func(t *testing.T) {
			r := newTestContentRun(t)
			r.failFor["update"] = true
			req := r.request(t)
			if !checked {
				req.ModuleFailure = nil
			}

			result, err := execute(req)

			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			for _, key := range []string{"first", "local", "last"} {
				if got := string(readFile(t, filepath.Join(r.workspace, "agents", key+".md"))); got != "new "+key {
					t.Errorf("%s = %q, want it written", key, got)
				}
			}
			failed := false
			for _, action := range result.Actions {
				failed = failed || (action.Ref.Key == "update" && action.Taken == domain.TakenFailed)
			}
			if !failed {
				t.Errorf("no failed action for the item: %+v", result.Actions)
			}
		})
	}
}
