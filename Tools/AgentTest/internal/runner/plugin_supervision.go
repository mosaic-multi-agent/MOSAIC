package runner

// Supervision of a harness that reports its plugin. A run whose plugin is not
// active says nothing about the subject: it is stopped, and the cause is
// recorded as a failure of the tool.

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strings"
	"time"

	"mosaic-agent-test/internal/domain"
)

// DefaultPluginActivationLimit is how long after the launch a plugin may take
// to prove that it is active.
const DefaultPluginActivationLimit = 60 * time.Second

// superviseWithPlugin is superviseExecution with the plugin of the run watched
// beside it. It returns the fault records to add to the run's evidence.
func superviseWithPlugin(ctx context.Context, d Deps, req Request, sb domain.Sandbox,
	plan domain.SpawnPlan) (domain.SubjectResult, []domain.LogRecord, error) {
	reporter, ok := d.Adapter.(domain.PluginStatusReporter)
	if !ok {
		res, err := superviseExecution(ctx, d, sb, plan, req.Settings)
		return res, nil, err
	}

	runCtx, stopRun := context.WithCancel(ctx)
	defer stopRun()

	watch := pluginWatch{reporter: reporter, sandbox: sb, clock: d.Clock, limit: d.PluginActivationLimit}
	if watch.limit == 0 {
		watch.limit = DefaultPluginActivationLimit
	}
	if plan.PluginProofAtFirstOutput {
		firstOutput := make(chan struct{}, 1)
		watch.firstOutput = firstOutput
		plan.OnFirstOutput = func() {
			select {
			case firstOutput <- struct{}{}:
			default:
			}
		}
	}

	done := make(chan struct{})
	stopped := make(chan string, 1)
	go func() {
		if cause := watch.run(runCtx, done); cause != "" {
			stopped <- cause
			stopRun()
		}
		close(stopped)
	}()

	res, err := superviseExecution(runCtx, d, sb, plan, req.Settings)
	close(done)

	cause := <-stopped
	switch {
	case cause != "":
		// The watch stopped the run, not the caller.
		res.Cancelled = false
		err = nil
	case !res.FailedStart():
		cause = watch.faultAfterRun(context.WithoutCancel(ctx))
	}
	if cause == "" {
		return res, nil, err
	}
	res.Disposition = domain.DispositionInfrastructureStop
	return res, []domain.LogRecord{{
		Kind:      domain.RecordRun,
		Event:     domain.RunEventInfrastructureFault,
		TestID:    req.Test.Definition.Name,
		RunNumber: req.Key.RunNumber,
		Timestamp: d.Clock.Now(),
		Detail:    cause,
	}}, err
}

type pluginWatch struct {
	reporter domain.PluginStatusReporter
	sandbox  domain.Sandbox
	clock    domain.Clock
	limit    time.Duration
	// firstOutput signals the subject's first output line. It is nil unless the
	// plugin must have proved itself by then.
	firstOutput <-chan struct{}
}

// run checks the plugin and the stop file until a reason to stop the run is
// found, which it returns, or until done or ctx closes.
func (w pluginWatch) run(ctx context.Context, done <-chan struct{}) string {
	started := w.clock.Now()
	ticker := time.NewTicker(SentinelPollInterval)
	defer ticker.Stop()
	proofDue := false
	for {
		select {
		case <-done:
			return ""
		case <-ctx.Done():
			return ""
		case <-w.firstOutput:
			proofDue = true
			if cause := w.startCheck(ctx); cause != "" {
				return cause
			}
			continue
		case <-ticker.C:
		}
		if cause := stopFileCause(w.sandbox); cause != "" {
			return cause
		}
		status, err := w.reporter.PluginStatus(ctx, w.sandbox)
		switch {
		case err == nil && status.State == domain.PluginActive:
		case err == nil && status.State == domain.PluginInactive:
			return inactiveCause(status)
		case err == nil && proofDue:
			return "the plugin no longer proves that it is active"
		case w.clock.Now().Sub(started) >= w.limit:
			return "the plugin did not prove that it is active within " + w.limit.String()
		}
	}
}

// startCheck reports why the run has to stop at the subject's first output
// line, or "" when the plugin is active then.
func (w pluginWatch) startCheck(ctx context.Context) string {
	const atStart = "the plugin was not proved active at the subject's first output: "
	status, err := w.reporter.PluginStatus(ctx, w.sandbox)
	switch {
	case ctx.Err() != nil:
		return ""
	case err != nil:
		return atStart + "its status could not be read: " + err.Error()
	case status.State == domain.PluginActive:
		return ""
	case status.State == domain.PluginInactive:
		return atStart + inactiveCause(status)
	default:
		return atStart + "it left no proof"
	}
}

// faultAfterRun reports why a run that ended by itself is still a failure of
// the tool, or "".
func (w pluginWatch) faultAfterRun(ctx context.Context) string {
	if cause := stopFileCause(w.sandbox); cause != "" {
		return cause
	}
	status, err := w.reporter.PluginStatus(ctx, w.sandbox)
	switch {
	case err != nil:
		return "the plugin status could not be read: " + err.Error()
	case status.State == domain.PluginActive:
		return ""
	case status.State == domain.PluginInactive:
		return inactiveCause(status)
	default:
		return "the plugin never proved that it is active"
	}
}

func inactiveCause(status domain.PluginStatus) string {
	if status.Cause == "" {
		return "the plugin is not active"
	}
	return status.Cause
}

// stopFileCause returns the cause written in the stop file, or "" when there is
// no stop file.
func stopFileCause(sb domain.Sandbox) string {
	data, err := os.ReadFile(sb.InfrastructureStopPath())
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	if cause := strings.TrimSpace(string(data)); err == nil && cause != "" {
		return cause
	}
	return "the test tool asked for the run to be stopped, without a readable cause"
}
