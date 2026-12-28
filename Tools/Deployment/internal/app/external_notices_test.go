package app_test

// external_notices_test.go follows a notice from an external module's answer to the plan and
// the TODO file of a deployment.

import (
	"context"
	"os"
	"strings"
	"testing"

	"mosaic-deploy/internal/domain"
	"mosaic-deploy/internal/plan"
)

const (
	noticeSubject  = "terminal"
	noticeDetail   = "NOTICE_DETAIL network access has to be enabled by hand"
	noticeFragment = "NOTICE_FRAGMENT = true"
	// noticeAgent is a deployed agent of the parity catalog that lists tools.
	noticeAgent = "parity-runner"
)

// planCapture keeps the plans built by the wrapped planner.
type planCapture struct {
	plan.Planner
	plans []domain.Plan
}

func (c *planCapture) Build(ctx context.Context, in plan.Input) (domain.Plan, error) {
	built, err := c.Planner.Build(ctx, in)
	c.plans = append(c.plans, built)
	return built, err
}

// deployWithNotice deploys over a module that returns one notice for every agent with tools.
func deployWithNotice(t *testing.T) (domain.RunSummary, []domain.Plan) {
	t.Helper()
	env := newTestTextEnv(t, bothRegions("1.0.0", "2.0.0"))
	env.module.fail(t, moduleFault{Notices: []map[string]string{
		{"subject": noticeSubject, "detail": noticeDetail, "fragment": noticeFragment},
	}})
	captured := &planCapture{Planner: env.planner.inner}
	env.planner.inner = captured

	summary, err := env.svc.DeployNew(context.Background(), textDeployRequest(t.TempDir(), textHarnessID))

	if err != nil {
		t.Fatalf("DeployNew: %v", err)
	}
	return summary, captured.plans
}

func TestExternalNotices_Deploy_PlanCarriesTheNoticeOnceForTheAgent(t *testing.T) {
	_, plans := deployWithNotice(t)

	if len(plans) != 1 {
		t.Fatalf("plans built = %d, want 1", len(plans))
	}
	var got []domain.Gap
	for _, g := range plans[0].Gaps {
		if g.Kind == domain.GapToolCapabilityWithheld && g.Owner == noticeAgent {
			got = append(got, g)
		}
	}
	want := domain.Gap{Kind: domain.GapToolCapabilityWithheld, Owner: noticeAgent,
		Subject: noticeSubject, Detail: noticeDetail, Fragment: noticeFragment}
	if len(got) != 1 || got[0] != want {
		t.Errorf("plan gaps of %s = %+v, want exactly %+v", noticeAgent, got, want)
	}
}

func TestExternalNotices_Deploy_TodoFileListsTheNoticeOnceAsAToolMapping(t *testing.T) {
	summary, _ := deployWithNotice(t)

	var got []domain.TodoItem
	for _, item := range summary.Todos {
		if item.Owner == noticeAgent && item.Detail == noticeDetail {
			got = append(got, item)
		}
	}
	if len(got) != 1 {
		t.Fatalf("TODO items of %s with the notice = %+v, want exactly one (all: %+v)", noticeAgent, got, summary.Todos)
	}
	if got[0].Category != domain.TodoToolMappings || got[0].Subject != noticeSubject || got[0].Fragment != noticeFragment {
		t.Errorf("TODO item = %+v, want category %v, subject %q and the fragment",
			got[0], domain.TodoToolMappings, noticeSubject)
	}
	data, err := os.ReadFile(summary.TodoFilePath)
	if err != nil {
		t.Fatalf("read TODO file %q: %v", summary.TodoFilePath, err)
	}
	for _, want := range []string{noticeAgent, noticeSubject, noticeDetail, noticeFragment} {
		if !strings.Contains(string(data), want) {
			t.Errorf("TODO file does not mention %q:\n%s", want, data)
		}
	}
}
