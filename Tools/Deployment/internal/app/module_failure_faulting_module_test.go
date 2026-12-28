package app_test

// module_failure_faulting_module_test.go wraps a built-in module as an external module whose
// chosen request fails, and runs transforms over it. It serves the transforms whose harnesses
// the scripted module cannot stand in for: they are selected by their harness ids.

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/harness/external"
)

// faultingModule counts the requests of a built-in module and fails those of method from the
// nth on. It keeps its first failure, as the external client does.
type faultingModule struct {
	domain.HarnessModule
	method string
	nth    int
	counts map[string]int
	failed error
}

func (m *faultingModule) Ref() domain.HarnessRef {
	ref := m.HarnessModule.Ref()
	ref.Tier = domain.TierExternal
	return ref
}

func (m *faultingModule) LoadHarnessText() error { return nil }
func (m *faultingModule) RunFailure() error      { return m.failed }

func (m *faultingModule) request(method string) error {
	m.counts[method]++
	if method != m.method || m.counts[method] < m.nth {
		return nil
	}
	err := &external.RequestError{Method: method, Code: "internal", Message: moduleFailureMarker}
	if m.failed == nil {
		m.failed = err
	}
	return err
}

func (m *faultingModule) TargetPath(req domain.TargetPathRequest) (string, error) {
	if err := m.request("target_path"); err != nil {
		return "", err
	}
	return m.HarnessModule.TargetPath(req)
}

func (m *faultingModule) Tools(req domain.ToolRequest) (domain.ToolResult, error) {
	if err := m.request("tools"); err != nil {
		return domain.ToolResult{}, err
	}
	return m.HarnessModule.Tools(req)
}

func (m *faultingModule) Frontmatter(req domain.FrontmatterRequest) (domain.FrontmatterPlan, error) {
	if err := m.request("frontmatter"); err != nil {
		return domain.FrontmatterPlan{}, err
	}
	return m.HarnessModule.Frontmatter(req)
}

func (m *faultingModule) HookPlan(req domain.HookPlanRequest) (domain.HookPlan, error) {
	if err := m.request("hook_plan"); err != nil {
		return domain.HookPlan{}, err
	}
	return m.HarnessModule.HookPlan(req)
}

// faultingTransform is a transform with one side wrapped in a faultingModule.
type faultingTransform struct {
	name string
	// onSource wraps the source module; otherwise the target module.
	onSource bool
	// methods are the module methods a run of this transform requests of that side.
	methods []string
	// prepare wires the workspace and service; wrap must be among the options.
	prepare func(t *testing.T, wrap func(*app.Deps)) (*trRun, app.TransformHarnessRequest)
	src     string
	tgt     string
}

// start prepares the transform with a module that fails method from the nth request on.
func (f faultingTransform) start(t *testing.T, method string, nth int) (*trRun, app.TransformHarnessRequest, *faultingModule) {
	t.Helper()
	id := f.tgt
	if f.onSource {
		id = f.src
	}
	module := &faultingModule{method: method, nth: nth, counts: map[string]int{}}
	r, req := f.prepare(t, func(d *app.Deps) {
		reg, ok := d.Registry.(*stubRegistry)
		if !ok {
			t.Fatalf("registry is %T, want *stubRegistry", d.Registry)
		}
		module.HarnessModule = reg.modules[id]
		reg.modules[id] = module
	})
	return r, req, module
}

// assertEveryRequestFails fails each request the clean run of f sends, one run per request, and
// requires the module's failure, a zero result and an unchanged workspace.
func assertEveryRequestFails(t *testing.T, f faultingTransform) {
	t.Helper()
	clean, req, counted := f.start(t, "", 0)
	clean.mustRun(req)
	for _, method := range f.methods {
		n := counted.counts[method]
		if n == 0 {
			t.Errorf("the clean transform sent no %s request", method)
		}
		for nth := 1; nth <= n; nth++ {
			t.Run(fmt.Sprintf("%s request %d", method, nth), func(t *testing.T) {
				assertFaultingRunFails(t, f, method, nth)
			})
		}
	}
}

func assertFaultingRunFails(t *testing.T, f faultingTransform, method string, nth int) {
	t.Helper()
	r, req, _ := f.start(t, method, nth)
	before := r.snapshot()

	res, err := r.run(req)

	if diff := trSameTree(before, r.snapshot()); diff != "" {
		t.Errorf("workspace changed: %s", diff)
	}
	if !reflect.DeepEqual(res, app.TransformHarnessResult{}) {
		t.Errorf("result = %+v, want the zero result", res)
	}
	if errors.Is(err, app.ErrRunReverted) {
		t.Errorf("error = %v, want the module failure, not a reverted run", err)
	}
	assertModuleFailed(t, err, method, textError)
}
