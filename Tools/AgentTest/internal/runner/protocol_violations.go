package runner

import (
	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/protocolcheck"
)

// collaboratorProtocolViolations checks every collaborator response recorded
// in records against the Communication Protocol, tallied by class. Each
// response's context comes from the invocation it answers, correlated by
// sequence number, per the contract runner is the one component positioned to
// resolve: it is the only package holding both sides of every message pair.
func collaboratorProtocolViolations(records []domain.LogRecord) map[domain.ViolationClassKey]int {
	invocations := make(map[int]domain.TaskMessage, len(records))
	for _, rec := range records {
		if rec.Kind == domain.RecordStart && rec.Message != nil {
			invocations[rec.Seq] = *rec.Message
		}
	}

	counts := map[domain.ViolationClassKey]int{}
	for _, rec := range records {
		response := collaboratorResponse(rec)
		if response == "" {
			continue
		}

		ctx := protocolcheck.UnknownRequest
		if inv, ok := invocations[rec.Seq]; ok {
			ctx = protocolcheck.ResponseContextFor(inv)
		}

		result := protocolcheck.CheckResponse(response, ctx)
		for class, n := range result.CountByClass() {
			counts[domain.ViolationClassKey(class)] += n
		}
	}
	return counts
}

// collaboratorResponse is the reply an end record carries when the tool
// delivered it. Empty for any other record.
func collaboratorResponse(rec domain.LogRecord) string {
	if rec.Kind == domain.RecordEnd && rec.Finish == domain.FinishDelivered && rec.Reply != nil {
		return *rec.Reply
	}
	return ""
}
