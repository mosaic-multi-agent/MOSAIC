package session_test

// Tests of the debug entries of an in-run manual-dispatch request that replaced
// an agent retry: the applied and the cancelled entry name the retry and are
// distinguishable from the entries of a request that replaced an ordinary
// engine dispatch or answered a routing consultation.

import (
	"context"
	"testing"

	"mosaic-run/internal/domain"
)

const agentRetryDecision = "agent_retry"

// retrySignature is what tells the three kinds of replaced decision apart in
// an entry: the decision, the retry the request replaced and the message.
type retrySignature struct {
	decision string
	retry    string
	message  string
}

func signatureOf(e sessionLogEntry) retrySignature {
	decision, _ := e.field("decision")
	retry, _ := e.field("retry")
	return retrySignature{decision: decision, retry: retry, message: e.Message}
}

// appliedEntry returns the single applied entry of the run.
func appliedEntry(t *testing.T, rig *inRunRig) sessionLogEntry {
	t.Helper()
	entries := rig.logger.entriesOf(domain.EventSessionRequestApplied)
	if len(entries) != 1 {
		t.Fatalf("want one %s entry, got %d (events %v)", domain.EventSessionRequestApplied, len(entries), rig.logger.allEvents())
	}
	return entries[0]
}

// cancelledEntry returns the single cancelled entry of the run.
func cancelledEntry(t *testing.T, rig *inRunRig) sessionLogEntry {
	t.Helper()
	entries := rig.cancelledEntries()
	if len(entries) != 1 {
		t.Fatalf("want one %s entry, got %d (events %v)", domain.EventSessionRequestCancelled, len(entries), rig.logger.allEvents())
	}
	return entries[0]
}

func TestSession_InRunManual_AgentRetry_AppliedEntryNamesTheReplacedRetry(t *testing.T) {
	for _, c := range retryCases() {
		t.Run(c.name, func(t *testing.T) {
			rig := retryRig(t, linearDialogue(t, "1", "redo it myself"), c, true)

			got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, domain.ExecutionModeAuto))

			requireRunStatus(t, got, err, domain.RunCompleted)
			e := appliedEntry(t, rig)
			requireFields(t, e, map[string]string{
				"request": string(domain.InRunRequestManualDispatch), "decision": agentRetryDecision, "retry": c.retry, "row": "1",
			})
			if kind, _ := e.field("kind"); kind != "" {
				t.Errorf("want no deviation kind on a replaced retry, got %q", kind)
			}
		})
	}
}

func TestSession_InRunManual_AgentRetry_CancelledEntryNamesTheReplacedRetry(t *testing.T) {
	for _, c := range retryCases() {
		t.Run(c.name, func(t *testing.T) {
			rig := retryRig(t, newManualUser(t), c, true) // unscripted dialogue: Esc

			got, err := rig.ses.Start(context.Background(), configForMode(rig.orchPath, domain.ExecutionModeAuto))

			requireRunStatus(t, got, err, domain.RunCompleted)
			e := cancelledEntry(t, rig)
			requireFields(t, e, map[string]string{
				"request": string(domain.InRunRequestManualDispatch), "decision": agentRetryDecision, "retry": c.retry, "row": "1",
			})
		})
	}
}

func TestSession_InRunManual_AppliedEntry_DistinguishesAgentRetryEngineDispatchAndConsultation(t *testing.T) {
	retryRun := retryRig(t, linearDialogue(t, "1", "redo"), partiallyDoneCase(), true)
	if _, err := retryRun.ses.Start(context.Background(), configForMode(retryRun.orchPath, domain.ExecutionModeAuto)); err != nil {
		t.Fatalf("agent retry run: %v", err)
	}
	engineRun, _, err := runManualRedoOfA(t, domain.ExecutionModeAuto)
	if err != nil {
		t.Fatalf("engine dispatch run: %v", err)
	}
	consultant := &scriptedRoutingConsultant{}
	consultant.queueDispatch("agent-a", "start", 0)
	consultant.queueStop("done")
	consultRun := orchestratedRig(t, linearDialogue(t, "2", "do b"), consultant)
	consultRun.queueOK("agent-a", 1)
	consultRun.queueOK("agent-b", 1)
	consultRun.requestOnceAt("agent-a")
	if _, err := consultRun.ses.Start(context.Background(), baseOrchestratedConfig(consultRun.orchPath)); err != nil {
		t.Fatalf("consultation run: %v", err)
	}

	retrySig := signatureOf(appliedEntry(t, retryRun))
	engineSig := signatureOf(appliedEntry(t, engineRun))
	consultSig := signatureOf(appliedEntry(t, consultRun))

	if retrySig == engineSig || retrySig == consultSig || engineSig == consultSig {
		t.Errorf("want three distinguishable entries, got retry %+v, engine dispatch %+v, consultation %+v", retrySig, engineSig, consultSig)
	}
	if engineSig.retry != "" || consultSig.retry != "" {
		t.Errorf("want no retry field outside a replaced retry, got engine dispatch %q, consultation %q", engineSig.retry, consultSig.retry)
	}
	if retrySig.decision != agentRetryDecision || engineSig.decision != "engine_dispatch" || consultSig.decision != "routing_consultation" {
		t.Errorf("want decisions agent_retry, engine_dispatch, routing_consultation, got %q, %q, %q",
			retrySig.decision, engineSig.decision, consultSig.decision)
	}
}

func TestSession_InRunManual_CancelledEntry_DistinguishesAgentRetryEngineDispatchAndConsultation(t *testing.T) {
	retryRun := retryRig(t, newManualUser(t), partiallyDoneCase(), true)
	if _, err := retryRun.ses.Start(context.Background(), configForMode(retryRun.orchPath, domain.ExecutionModeAuto)); err != nil {
		t.Fatalf("agent retry run: %v", err)
	}
	engineRun := linearRig(t, newManualUser(t))
	engineRun.queueOK("agent-a", 1)
	engineRun.queueOK("agent-b", 1)
	engineRun.requestOnceAt("agent-a")
	if _, err := engineRun.ses.Start(context.Background(), configForMode(engineRun.orchPath, domain.ExecutionModeAuto)); err != nil {
		t.Fatalf("engine dispatch run: %v", err)
	}
	consultant := &scriptedRoutingConsultant{}
	consultant.queueDispatch("agent-a", "start", 0)
	consultant.queueDispatch("agent-b", "after the cancel", 1)
	consultant.queueStop("done")
	consultRun := orchestratedRig(t, newManualUser(t), consultant)
	consultRun.queueOK("agent-a", 1)
	consultRun.queueOK("agent-b", 1)
	consultRun.requestOnceAt("agent-a")
	if _, err := consultRun.ses.Start(context.Background(), baseOrchestratedConfig(consultRun.orchPath)); err != nil {
		t.Fatalf("consultation run: %v", err)
	}

	retrySig := signatureOf(cancelledEntry(t, retryRun))
	engineSig := signatureOf(cancelledEntry(t, engineRun))
	consultSig := signatureOf(cancelledEntry(t, consultRun))

	if retrySig == engineSig || retrySig == consultSig || engineSig == consultSig {
		t.Errorf("want three distinguishable entries, got retry %+v, engine dispatch %+v, consultation %+v", retrySig, engineSig, consultSig)
	}
	if engineSig.retry != "" || consultSig.retry != "" {
		t.Errorf("want no retry field outside a replaced retry, got engine dispatch %q, consultation %q", engineSig.retry, consultSig.retry)
	}
	if retrySig.decision != agentRetryDecision || engineSig.decision != "engine_dispatch" || consultSig.decision != "routing_consultation" {
		t.Errorf("want decisions agent_retry, engine_dispatch, routing_consultation, got %q, %q, %q",
			retrySig.decision, engineSig.decision, consultSig.decision)
	}
}
