package interceptor

// The guard on the pre phase: a dispatch is only answered while the plugin is
// proven active. Otherwise it is refused and never numbered, so neither a stub
// reply nor a real collaborator answers it, and the run is asked to stop.

import (
	"context"
	"fmt"
	"os"

	"mosaic-agent-test/internal/domain"
)

// pluginFault reports why a dispatch must not be answered, or "" when it may.
// An adapter that reports no plugin status is not guarded.
func pluginFault(ctx context.Context, cfg Config) string {
	reporter, ok := cfg.Adapter.(domain.PluginStatusReporter)
	if !ok {
		return ""
	}
	status, err := reporter.PluginStatus(ctx, domain.Sandbox{
		ControlDir: cfg.ControlDir,
		SubjectDir: cfg.SubjectDir,
		Key:        domain.RunKey{TestName: cfg.TestID, RunNumber: cfg.RunNumber, RunID: cfg.RunID},
	})
	switch {
	case err != nil:
		return "the plugin status could not be read: " + err.Error()
	case status.State == domain.PluginActive:
		return ""
	case status.Cause != "":
		return status.Cause
	default:
		return "the plugin has not proven that it is active"
	}
}

// refuseForPlugin records the fault, refuses the call and then writes the stop
// file, so the run is not stopped before the refusal reaches the harness.
func (s *interception) refuseForPlugin(cause string) int {
	fault := faultRecord(s.now(), domain.InfrastructureFault{
		CorrelationToken: s.call.CorrelationToken, Cause: cause,
	})
	fault.TestID, fault.RunNumber = s.cfg.TestID, s.cfg.RunNumber
	if err := s.cfg.Log.Append(fault); err != nil {
		s.diagnose(fmt.Errorf("recording the plugin fault: %w", err))
	}

	reply, err := s.cfg.Adapter.TranslateOutcome(domain.InterceptionOutcome{
		Kind:             domain.OutcomeHalt,
		HaltReason:       domain.HaltPluginInactive,
		CorrelationToken: s.call.CorrelationToken,
		Message:          RefusalText,
		StopRun:          true,
	}, s.call)
	if err != nil {
		return s.fail(fmt.Errorf("translating the plugin refusal: %w", err))
	}
	if _, err := s.cfg.Out.Write(reply); err != nil {
		return s.fail(fmt.Errorf("writing the plugin refusal: %w", err))
	}

	stopPath := domain.Sandbox{ControlDir: s.cfg.ControlDir}.InfrastructureStopPath()
	if err := os.WriteFile(stopPath, []byte(cause), 0o644); err != nil {
		s.diagnose(fmt.Errorf("writing the stop file: %w", err))
	}
	return 0
}
