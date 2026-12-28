package app_test

// module_failure_sweep_test.go specifies that every request of a run can stop it, not only the
// first one of its method.

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

// requestCount runs the flow with a working module and counts its requests of method.
func requestCount(t *testing.T, flow failureFlow, method string) int {
	t.Helper()
	env := newTestFailureEnv(t)
	ws := flow.prepare(t, env)
	env.module.clearDetail(t)
	if err := flow.run(context.Background(), env, ws, false, true); err != nil {
		t.Fatalf("clean run: %v", err)
	}
	n := countRequests(env.module.dir, method, "")
	if n == 0 {
		t.Fatalf("the clean run sent no %s request", method)
	}
	return n
}

func TestModuleFailure_AnyRequestOfARun_FailsTheRunAndWritesNothing(t *testing.T) {
	swept := []string{"tools", "target_path", "hook_plan"}
	for _, flow := range allFailureFlows() {
		for _, method := range flow.methods {
			if !slices.Contains(swept, method) {
				continue
			}
			t.Run(flow.name+" on "+method, func(t *testing.T) {
				for nth := 1; nth <= requestCount(t, flow, method); nth++ {
					t.Run(fmt.Sprintf("request %d", nth), func(t *testing.T) {
						env := newTestFailureEnv(t)
						ws := flow.prepare(t, env)
						fault := moduleFault{Method: method, Nth: nth, Mode: textError}

						assertRunFails(t, env, flow, ws, fault, false)
					})
				}
			})
		}
	}
}
