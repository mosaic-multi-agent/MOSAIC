package session

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"mosaic-common/interaction"
	"mosaic-run/internal/domain"
)

// consultRoute handles the full consultation-record-reread-dispatch cycle for
// one routing decision. It is called whenever the session must defer a routing
// choice to the RoutingConsultant -- both for orchestrated-mode normal flow
// (Consult decision) and for deviations (Deviation decision, harness errors,
// HITL escalations) when Routing is wired.
//
// All mutable loop state is passed as pointers so that consultRoute's writes
// are immediately visible to the caller on return.
//
// Returns done=true with a final outcome when the run should terminate.
// Returns done=false when the dispatch loop should continue.
func (s *sessionImpl) consultRoute(
	ctx context.Context,
	deviation *domain.DeviationInfo,
	state *domain.ArtifactState,
	seq *int,
	lastResponse **domain.ProtocolResponse,
	prevWorkflowStep **domain.CompletedStep,
	stages *domain.BlockSchedules,
	table domain.RoutingTable,
	agents map[string]domain.AgentReference,
	config domain.RunConfig,
	declaredInfraAgents []domain.DeclaredInfraAgent,
	admitted domain.AdmittedWorkflow,
	antiLoop *antiLoopState,
) (done bool, outcome domain.RunOutcome, outErr error) {
	// A stop requested before the consultation begins takes effect first.
	if stopped, stopOut := s.stopBeforeConsult(); stopped {
		return true, stopOut, nil
	}

	// Build the consultation request.
	req := routingRequest(config, deviation, *state, stages, *lastResponse)

	// Route to the appropriate resolver; handle errors and terminal instructions.
	instr, selDone, selOut, selErr := s.consultSelectResolver(ctx, req, config)
	if selErr != nil || selDone {
		return selDone, selOut, selErr
	}
	return s.consultCarryOut(ctx, instr.Dispatch, state, seq, lastResponse, prevWorkflowStep,
		stages, table, agents, config, declaredInfraAgents, admitted, antiLoop)
}

// consultCarryOut carries out a dispatch instruction the routing consultant
// returned and the session validated: it resolves the target, re-reads the
// artifact, invokes the agent and applies the response. Returns done=true with
// a final outcome when the run should terminate.
func (s *sessionImpl) consultCarryOut(
	ctx context.Context,
	dispInstr *domain.DispatchInstruction,
	state *domain.ArtifactState,
	seq *int,
	lastResponse **domain.ProtocolResponse,
	prevWorkflowStep **domain.CompletedStep,
	stages *domain.BlockSchedules,
	table domain.RoutingTable,
	agents map[string]domain.AgentReference,
	config domain.RunConfig,
	declaredInfraAgents []domain.DeclaredInfraAgent,
	admitted domain.AdmittedWorkflow,
	antiLoop *antiLoopState,
) (done bool, outcome domain.RunOutcome, outErr error) {
	// The row and stage to record come from the validated instruction.
	row, effectiveStage, tDone, tOut := s.resolveConsultTarget(table, dispInstr, agents, admitted, *stages)
	if tDone {
		return true, tOut, nil
	}

	// A stop requested during the consultation discards its decision visibly.
	if stopped, stopOut := s.discardDecisionOnStop(ctx, dispInstr, effectiveStage); stopped {
		return true, stopOut, nil
	}

	// The consultation itself writes nothing to the artifact: no Execution Log
	// row, no global_sequence advance, no current_state change. Re-read the
	// artifact so any Workflow Notes the orchestrator appended directly during
	// its deliberation are visible to the session before any later state write.
	if rereadErr := s.consultReread(ctx, state, seq); rereadErr != nil {
		s.deps.Debug.Log(domain.EventSessionConsultFailed, "artifact unreadable after the consultation: "+rereadErr.Error())
		return true, domain.RunOutcome{
			Status:  domain.RunFailed,
			Message: "artifact unreadable after the consultation: " + rereadErr.Error(),
			Cause:   rereadErr,
		}, nil
	}

	// Resolve the artifacts and HITL: row defaults as the engine resolves them,
	// explicit overrides verbatim. A resolution failure ends the run unrecorded.
	payload, payloadErr := resolveConsultPayload(dispInstr, row, effectiveStage, *stages)
	if payloadErr != nil {
		s.deps.Debug.Log(domain.EventSessionConsultFailed, "consultation dispatch defaults unresolvable: "+payloadErr.Error(),
			domain.F("agent", dispInstr.Agent),
			domain.F("row", strconv.Itoa(int(domain.WorkflowRowFromIndex(dispInstr.RowIndex)))),
		)
		return true, domain.RunOutcome{
			Status:  domain.RunStoppedByConsultant,
			Message: "consultation failed: cannot resolve dispatch artifacts: " + payloadErr.Error(),
			Cause:   payloadErr,
		}, nil
	}

	payload.Inputs = expandInputWildcards(config.RunFolder, state.RunID, payload.Inputs)

	// Resolve the dispatched agent and build the ProtocolRequest.
	agentRef, agentReq, phase, dispSeq, ok := buildConsultAgentRequest(
		dispInstr, agents, row, payload, *seq, *state,
	)
	if !ok {
		return true, domain.RunOutcome{Status: domain.RunFailed, Message: "consultant dispatched unknown agent: " + dispInstr.Agent}, nil
	}

	// Anti-loop guard: prevent the same agent from being dispatched more than
	// maxConsecutiveSameAgentDispatches consecutive times for the same step.
	if !antiLoop.recordDispatch(dispInstr.RowIndex, agentRef.Identifier) {
		if stopOut, stop := s.guardEscalationExhausted(antiLoop, agentRef.Identifier, dispInstr.RowIndex); stop {
			return true, stopOut, nil
		}
		s.deps.Debug.Log(domain.EventSessionDeviation, "anti-loop guard triggered; escalating instead of dispatching",
			domain.F("agent", agentRef.Identifier),
			domain.F("count", strconv.Itoa(antiLoop.count)),
			domain.F("row", strconv.Itoa(int(domain.WorkflowRowFromIndex(dispInstr.RowIndex)))),
		)
		var lastResp domain.ProtocolResponse
		if *lastResponse != nil {
			lastResp = **lastResponse
		}
		guardDevInfo := domain.DeviationInfo{
			Kind: domain.DeviationNonSuccess,
			Response: domain.ProtocolResponse{
				AgentInstanceID: fmt.Sprintf("%s#guard", agentRef.Identifier),
				StatusCode:      domain.StatusBLOCKED,
				StatusMessage: fmt.Sprintf("anti-loop guard: %q dispatched %d consecutive times for row %d; escalating",
					agentRef.Identifier, antiLoop.count, domain.WorkflowRowFromIndex(dispInstr.RowIndex)),
				ErrorCode: lastResp.ErrorCode,
			},
			CurrentRow:    dispInstr.RowIndex,
			CurrentPhase:  phase,
			ArtifactState: *state,
		}
		return s.consultRoute(ctx, &guardDevInfo, state, seq, lastResponse, prevWorkflowStep,
			stages, table, agents, config, declaredInfraAgents, admitted, antiLoop)
	}

	agentReq.HumanInTheLoop = s.takeHITLForNewStep(dispInstr.RowIndex, agentRef.Identifier, effectiveStage, agentReq.HumanInTheLoop)
	s.deps.Debug.Log(domain.EventSessionDispatchStart, "dispatching consultant-routed step",
		domain.F("agent", agentReq.AgentInstanceID),
		domain.F("phase", phase),
		domain.F("row", strconv.Itoa(int(domain.WorkflowRowFromIndex(dispInstr.RowIndex)))),
	)
	s.deps.Interact.Notify(ctx, interaction.Notice{
		Level:   interaction.NoticeInfo,
		Title:   agentReq.AgentInstanceID,
		Message: fmt.Sprintf("phase=%s iteration=%q status=running", phase, iterationNoticeValue(admitted.Table, dispInstr.RowIndex, effectiveStage)),
	})
	// Invoke the harness. A harness error is a deviation, not a crash.
	s.beginOutputs(ctx, config.RunFolder, agentReq.OutputArtifacts)
	response, invokeErr := s.invokeAndLog(ctx, agentRef, agentReq)
	if invokeErr != nil {
		return s.consultHandleHarnessErr(ctx, agentRef, agentReq, invokeErr, dispSeq, phase, effectiveStage,
			dispInstr, state, seq, lastResponse, prevWorkflowStep, stages,
			table, agents, config, declaredInfraAgents, admitted, antiLoop)
	}

	// Run HITL compliance verification. Use agentReq.HumanInTheLoop (which
	// already incorporates any HITLOverride from dispInstr) as effectiveHITL.
	finalResp, finalSeq, routed, routedResp, cont, hitlDone, hitlOut, hitlErr := s.runConsultHITL(
		ctx, agentRef, agentReq, response, dispSeq, agentReq.HumanInTheLoop, dispInstr, effectiveStage, phase,
		state, seq, lastResponse, prevWorkflowStep, stages,
		table, agents, config, declaredInfraAgents, admitted, antiLoop,
	)
	if cont || hitlDone || hitlErr != nil {
		return hitlDone, hitlOut, hitlErr
	}

	// Apply the accepted response and evaluate infrastructure triggers.
	return s.applyConsultStep(
		ctx, agentRef, agentReq, finalResp, finalSeq, routed, routedResp, phase, effectiveStage, dispInstr,
		state, seq, lastResponse, prevWorkflowStep, stages,
		table, agents, config, declaredInfraAgents, admitted, antiLoop,
	)
}

// routingRequest builds the routing consultation request: the schedule in
// force, the last response's status message and, as the last error reason,
// the deviation's Runner-constructed reason when it has one, else the last
// BLOCKED response's error reason.
func routingRequest(
	config domain.RunConfig,
	deviation *domain.DeviationInfo,
	state domain.ArtifactState,
	stages *domain.BlockSchedules,
	lastResponse *domain.ProtocolResponse,
) domain.ConsultationRequest {
	req := newConsultRequest(config, deviation, state, stages)
	req.Schedules = *stages
	if lastResponse != nil {
		msg := lastResponse.StatusMessage
		req.LastStatusMessage = &msg
		status := lastResponse.StatusCode
		req.LastStatus = &status
		req.LastErrorReason = domain.LastErrorReasonFor(lastResponse)
	}
	if deviation != nil && deviation.ErrorReason != "" {
		reason := deviation.ErrorReason
		req.LastErrorReason = &reason
	}
	return req
}

// consultSelectResolver routes a consultation request to the appropriate
// resolver (manual one-shot, primary, or primary-with-manual-fallback) and
// handles all terminal cases: consultation error, stop instruction, and
// missing dispatch instruction.
func (s *sessionImpl) consultSelectResolver(ctx context.Context, req domain.ConsultationRequest, config domain.RunConfig) (instr domain.RoutingInstruction, done bool, outcome domain.RunOutcome, err error) {
	var consultErr error
	var stop bool
	if use, origin := s.useManualResolver(req); use {
		instr, stop, consultErr = s.consultManual(ctx, req, origin)
		if errors.Is(consultErr, errManualRequestCancelled) {
			return instr, true, domain.RunOutcome{}, consultErr
		}
		if consultErr == nil && instr.CancelRequest != nil {
			// A stop requested during the dialogue wins over continuing.
			if stopped, stopOut := s.stopBeforeConsult(); stopped {
				return instr, true, stopOut, nil
			}
			instr, stop, consultErr = s.consultPrimary(ctx, req, config)
		}
	} else {
		instr, stop, consultErr = s.consultPrimary(ctx, req, config)
	}
	// The user handed the decision to the orchestrator: consult it for the
	// same decision (repeats when a force stop reopens the dialogue).
	for consultErr == nil && !stop && instr.AskOrchestrator != nil {
		instr, stop, consultErr = s.consultPrimary(ctx, withUserMessage(req, instr.AskOrchestrator.UserMessage), config)
	}
	// The artifact is read after every routing consultation, whatever its
	// outcome. Damage is repaired before the consultation's own result counts.
	var dc *damagedConsultation
	if !errors.As(consultErr, &dc) {
		dc = s.damageAfterConsult(ctx, consultErr)
	}
	if dc != nil {
		repaired, repairOut, ended := s.repairDamage(ctx, req, config, dc)
		if ended {
			return instr, true, repairOut, nil
		}
		instr, stop, consultErr = repaired, false, nil
	}
	if stop {
		return instr, true, forceStopStopOutcome(consultationSubject), nil
	}
	if consultErr != nil {
		s.deps.Debug.Log(domain.EventSessionConsultFailed, consultErr.Error())
		return instr, true, consultFailureOutcome(consultErr), nil
	}
	if out, ended := s.endingInstruction(instr); ended {
		return instr, true, out, nil
	}
	return instr, false, domain.RunOutcome{}, nil
}

// endingInstruction returns the outcome of a consultant instruction that ends
// the run: a stop, or an instruction with neither stop nor dispatch. ended is
// false for a dispatch.
func (s *sessionImpl) endingInstruction(instr domain.RoutingInstruction) (out domain.RunOutcome, ended bool) {
	if instr.Stop != nil {
		s.deps.Debug.Log(domain.EventSessionConsultStop, "consultant stop instruction",
			domain.F("reason", instr.Stop.Reason),
		)
		return domain.RunOutcome{
			Status:     domain.RunStoppedByConsultant,
			Message:    "consultant stop: " + instr.Stop.Reason,
			StopReason: instr.Stop.Reason,
		}, true
	}
	if instr.Dispatch == nil {
		s.deps.Debug.Log(domain.EventSessionConsultFailed, "instruction has neither stop nor dispatch")
		return domain.RunOutcome{
			Status:  domain.RunStoppedByConsultant,
			Message: "consultation failed: instruction has neither stop nor dispatch",
		}, true
	}
	return domain.RunOutcome{}, false
}

// consultReread re-reads the artifact after a successful routing consultation
// returns, before any later state write, so that any Workflow Notes the
// script orchestrator appended directly to the artifact during its
// deliberation are preserved. The consultation itself is never recorded: it
// consumes no global_sequence slot, writes no Execution Log row and does not
// move current_state. The session's local sequence follows the re-read
// artifact's global_sequence directly, so the agent the consultation
// dispatches takes the next Seq with no collision from a consultation row.
//
// The read is strict: an artifact that cannot be read ends the run, as no
// state write may follow a read that failed.
func (s *sessionImpl) consultReread(ctx context.Context, state *domain.ArtifactState, seq *int) error {
	freshState, readErr := s.deps.Store.Read(ctx)
	if readErr != nil {
		return readErr
	}
	*state = freshState
	*seq = state.GlobalSequence
	return nil
}

// buildConsultAgentRequest resolves the dispatched agent reference and builds
// the ProtocolRequest from the resolved payload, prefixing run-scoped paths.
// Returns ok=false when the agent identifier is not in agents.
func buildConsultAgentRequest(
	dispInstr *domain.DispatchInstruction,
	agents map[string]domain.AgentReference,
	row domain.RoutingRow,
	payload consultPayload,
	seq int,
	state domain.ArtifactState,
) (agentRef domain.AgentReference, agentReq domain.ProtocolRequest, phase string, dispSeq int, ok bool) {
	agentRef, ok = agents[dispInstr.Agent]
	if !ok {
		return domain.AgentReference{}, domain.ProtocolRequest{}, "", 0, false
	}
	var constraints string
	if dispInstr.Constraints != nil {
		constraints = *dispInstr.Constraints
	}
	dispSeq = seq + 1
	folder := domain.RunScopedFolder(state.RunID) + "/"
	agentReq = domain.ProtocolRequest{
		AgentInstanceID: fmt.Sprintf("%s#%d", agentRef.Identifier, dispSeq),
		RunID:           state.RunID,
		TaskDescription: dispInstr.TaskDescription,
		Constraints:     constraints,
		InputArtifacts:  domain.DedupArtifactPaths(state.RunID, resolveToRunScoped(payload.Inputs, folder)),
		OutputArtifacts: resolveToRunScoped(payload.Outputs, folder),
		HumanInTheLoop:  payload.HITL,
	}
	phase = row.PhaseParsed.Name
	return agentRef, agentReq, phase, dispSeq, true
}

// consultHandleHarnessErr handles a harness-level error from a consultant-
// routed invocation. It persists the failed attempt as a HARNESS_ERROR row,
// attempts a raw-text bypass, and on bypass failure either lets the engine
// re-dispatch (budget left) or calls consultRoute recursively. A pending
// in-run manual dispatch request replaces the bypass with the manual dialogue;
// Esc at its first step lets the bypass run once as without the request.
func (s *sessionImpl) consultHandleHarnessErr(
	ctx context.Context,
	agentRef domain.AgentReference,
	agentReq domain.ProtocolRequest,
	invokeErr error,
	dispSeq int,
	phase, effectiveStage string,
	dispInstr *domain.DispatchInstruction,
	state *domain.ArtifactState,
	seq *int,
	lastResponse **domain.ProtocolResponse,
	prevWorkflowStep **domain.CompletedStep,
	stages *domain.BlockSchedules,
	table domain.RoutingTable,
	agents map[string]domain.AgentReference,
	config domain.RunConfig,
	declaredInfraAgents []domain.DeclaredInfraAgent,
	admitted domain.AdmittedWorkflow,
	antiLoop *antiLoopState,
) (done bool, outcome domain.RunOutcome, err error) {
	if ctx.Err() != nil {
		return true, domain.RunOutcome{Status: domain.RunStopped, Message: "run stopped: context cancelled"}, nil
	}
	route := func() (bool, domain.RunOutcome, error) {
		return s.consultRoute(ctx, nil, state, seq, lastResponse, prevWorkflowStep,
			stages, table, agents, config, declaredInfraAgents, admitted, antiLoop)
	}
	attempt := forcedAttempt{req: agentReq, phase: phase, stage: effectiveStage, row: domain.WorkflowRowFromIndex(dispInstr.RowIndex)}
	if isForceStopped(invokeErr) {
		return s.forceStopAttempt(ctx, attempt, true, state, seq, lastResponse, antiLoop, route)
	}
	failed := failedAttempt{agent: agentRef, req: agentReq, phase: phase, stage: effectiveStage, rowIndex: dispInstr.RowIndex}
	harnessResp, recErr := s.recordHarnessFailure(ctx, state, failed, invokeErr)
	if recErr != nil {
		return true, domain.RunOutcome{Status: domain.RunFailed, Message: recErr.Error()}, recErr
	}
	// A pending in-run request replaces the bypass; Esc lets it run below.
	if s.takeOverBypass(failed, invokeErr, *state, table, antiLoop, false) {
		*lastResponse = &harnessResp
		if rDone, rOut, rErr := route(); !errors.Is(rErr, errManualRequestCancelled) {
			return rDone, rOut, rErr
		}
	}
	// Raw-text bypass: attempt one direct redispatch before triggering a
	// recursive consultRoute call.
	bypass := s.attemptRawTextBypass(ctx, state, table, failed, invokeErr, antiLoop)
	switch bypass.kind {
	case bypassSucceeded:
		finalResp, finalSeq, routed, routedResp, cont, hitlDone, hitlOut, hitlErr := s.runConsultHITL(
			ctx, agentRef, bypass.req, bypass.resp, bypass.seq, agentReq.HumanInTheLoop, dispInstr,
			effectiveStage, phase, state, seq, lastResponse, prevWorkflowStep, stages,
			table, agents, config, declaredInfraAgents, admitted, antiLoop,
		)
		if cont || hitlDone || hitlErr != nil {
			return hitlDone, hitlOut, hitlErr
		}
		return s.applyConsultStep(ctx, agentRef, bypass.req, finalResp, finalSeq, routed, routedResp, phase, effectiveStage, dispInstr,
			state, seq, lastResponse, prevWorkflowStep, stages,
			table, agents, config, declaredInfraAgents, admitted, antiLoop)
	case bypassForceStopped:
		return s.forceStopAttempt(ctx, forcedAttempt{req: bypass.req, phase: phase, stage: effectiveStage, row: domain.WorkflowRowFromIndex(dispInstr.RowIndex)},
			true, state, seq, lastResponse, antiLoop, route)
	case bypassRecordFailed:
		return true, domain.RunOutcome{Status: domain.RunFailed, Message: bypass.err.Error()}, bypass.err
	}
	*lastResponse = &harnessResp
	if isMechanicalRetryMode(state.Mode) && harnessErrorBudgetLeft(*state, table, dispInstr.RowIndex, effectiveStage) {
		// Budget remains: the engine decision re-dispatches the same row and stage.
		*seq = state.GlobalSequence
		return false, domain.RunOutcome{}, nil
	}
	devInfo := harnessErrorDeviation(failed, harnessResp, *state)
	return s.consultRoute(ctx, &devInfo, state, seq, lastResponse, prevWorkflowStep,
		stages, table, agents, config, declaredInfraAgents, admitted, antiLoop)
}
