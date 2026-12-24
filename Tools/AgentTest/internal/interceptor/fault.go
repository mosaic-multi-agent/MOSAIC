package interceptor

// The record of a failure of the test tool itself. A run that holds one is
// reported as an infrastructure failure rather than judged on its subject.

import (
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/invlog"
)

// RecordFault appends an infrastructure fault to the run's invocation log. It
// needs only the control directory.
func RecordFault(controlDir string, now time.Time, fault domain.InfrastructureFault) error {
	log := invlog.NewLog(domain.Sandbox{ControlDir: controlDir}.InvocationLogPath())
	return log.Append(faultRecord(now, fault))
}

// faultRecord builds the log record of fault. Its cause is never empty.
func faultRecord(now time.Time, fault domain.InfrastructureFault) domain.LogRecord {
	cause := fault.Cause
	if cause == "" {
		cause = "unknown failure of the test tool"
	}
	return domain.LogRecord{
		Kind:             domain.RecordRun,
		Event:            domain.RunEventInfrastructureFault,
		Timestamp:        now,
		Seq:              fault.Seq,
		CorrelationToken: fault.CorrelationToken,
		Detail:           cause,
	}
}
