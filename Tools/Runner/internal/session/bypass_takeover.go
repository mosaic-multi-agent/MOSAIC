package session

import (
	"context"
	"errors"
	"fmt"

	"mosaic-run/internal/domain"
)

// takeOverBypass reports whether a pending in-run manual dispatch request
// replaces the raw-text bypass of the failed attempt a. The bypass is an agent
// retry: with a request pending the manual dialogue opens instead and the
// bypass does not run. On true the request is held with the bypass as the
// step it replaces; the caller opens the dialogue. On false nothing is touched
// and the bypass runs as usual. The anti-loop guard is only read here, never
// counted, so the dialogue's dispatch or the bypass itself counts once.
//
// A request is not taken for a repair re-dispatch, when no manual resolver
// exists, when a graceful stop is confirmed or while the stop-screen one-shot
// is pending.
func (s *sessionImpl) takeOverBypass(a failedAttempt, invokeErr error, state domain.ArtifactState, table domain.RoutingTable, antiLoop *antiLoopState, repair bool) bool {
	if repair || s.deps.Manual == nil || s.manualDispatchPending || s.deps.StopRequested() {
		return false
	}
	if !bypassWouldRun(state, table, a, invokeErr, antiLoop) || !s.takeInRunManual() {
		return false
	}
	s.inRunManual.replaced = &domain.DispatchStep{
		Agent:    a.agent,
		Request:  a.req,
		Phase:    a.phase,
		Stage:    a.stage,
		RowIndex: a.rowIndex,
		Retry:    domain.RetryRawTextBypass,
	}
	antiLoop.escalations = 0
	return true
}

// bypassWouldRun reports whether attemptRawTextBypass would run the bypass for
// a, without counting the dispatch in the anti-loop guard.
func bypassWouldRun(state domain.ArtifactState, table domain.RoutingTable, a failedAttempt, invokeErr error, antiLoop *antiLoopState) bool {
	if !isRawTextHarnessError(invokeErr) {
		return false
	}
	if isMechanicalRetryMode(state.Mode) {
		return harnessErrorBudgetLeft(state, table, a.rowIndex, a.stage)
	}
	return antiLoop.dispatchAllowed(a.rowIndex, a.agent.Identifier)
}

// dispatchAllowed reports whether recordDispatch would allow the dispatch,
// without recording it.
func (a *antiLoopState) dispatchAllowed(rowIndex int, agentID string) bool {
	if a.waiver != nil && a.waiver() {
		return true
	}
	if rowIndex != a.rowIndex || agentID != a.lastAgent {
		return true
	}
	return a.count < maxConsecutiveSameAgentDispatches
}

// divertAutoBypass lets a pending request replace the raw-text bypass of an
// engine-routed dispatch: the manual dialogue opens as a routing consultation
// for the replaced retry. handled=false means the bypass proceeds, either
// because no request replaced it or because the user cancelled the request at
// the dialogue's first step.
func (s *sessionImpl) divertAutoBypass(ctx context.Context, rs *runStartCtx, step domain.DispatchStep, attempt failedAttempt, invokeErr error, harnessResp domain.ProtocolResponse) (out domain.RunOutcome, done, handled bool, err error) {
	if !s.takeOverBypass(attempt, invokeErr, rs.state, rs.table, &rs.antiLoop, s.repairRetry(rs, step)) {
		return domain.RunOutcome{}, false, false, nil
	}
	rs.lastResponse = &harnessResp
	cDone, cOut, cErr := s.consultRoute(ctx, nil, &rs.state, &rs.seq,
		&rs.lastResponse, &rs.prevWorkflowStep, &rs.stages,
		rs.table, rs.agents, rs.config, rs.declaredInfraAgents, rs.admitted, &rs.antiLoop)
	if errors.Is(cErr, errManualRequestCancelled) {
		return domain.RunOutcome{}, false, false, nil
	}
	return cOut, cDone, true, cErr
}

// divertHarnessErrorWithoutConsultant lets a pending request answer a harness
// error of an auto-routed dispatch when no routing consultant is configured:
// the manual dialogue opens instead of the run ending. handled=false means the
// run ends as it does without a request, including after the user cancelled
// the request at the dialogue's first step.
func (s *sessionImpl) divertHarnessErrorWithoutConsultant(ctx context.Context, rs *runStartCtx, attempt failedAttempt, harnessResp domain.ProtocolResponse) (out domain.RunOutcome, done, handled bool, err error) {
	if !s.manualResolverReady() {
		return domain.RunOutcome{}, false, false, nil
	}
	s.inRunManual.endsRunOnCancel = s.inRunManual.held && !s.manualDispatchPending
	rs.lastResponse = &harnessResp
	deviation := harnessErrorDeviation(attempt, harnessResp, rs.state)
	cDone, cOut, cErr := s.consultRoute(ctx, &deviation, &rs.state, &rs.seq,
		&rs.lastResponse, &rs.prevWorkflowStep, &rs.stages,
		rs.table, rs.agents, rs.config, rs.declaredInfraAgents, rs.admitted, &rs.antiLoop)
	if errors.Is(cErr, errManualRequestCancelled) {
		return domain.RunOutcome{}, false, false, nil
	}
	return cOut, cDone, true, cErr
}

// harnessErrorWithoutConsultantOutcome is the run end of a harness error with
// no routing consultant and no manual dialogue to answer it.
func (s *sessionImpl) harnessErrorWithoutConsultantOutcome(harnessResp domain.ProtocolResponse) domain.RunOutcome {
	msg := fmt.Sprintf("harness error: no routing consultant configured: %s", harnessResp.StatusMessage)
	s.deps.Debug.Log(domain.EventSessionDeviationUnresolved, msg)
	return domain.RunOutcome{Status: domain.RunDeviationUnresolved, Message: msg}
}
