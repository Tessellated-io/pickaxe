package task

import (
	"context"
	"fmt"
	"time"

	healthchecksio "github.com/tessellated-io/fractal/core/health/healthchecks-io"
	"github.com/tessellated-io/fractal/core/log"
	"github.com/tessellated-io/fractal/core/runner"
	"github.com/tessellated-io/fractal/core/traceid"
)

type PollFunc func(ctx context.Context, traceId traceid.TraceId) error

const (
	// The shortest check timeout healthchecks.io accepts
	minHealthcheckTimeout = time.Minute

	// How long after a missed ping healthchecks.io waits before alerting
	healthcheckGracePeriod = 10 * time.Minute
)

// Runs pollFn every pollDuration indefinitely, reporting each result to healthchecks.io.
//
// The check is registered before polling begins, and Start fails if that cannot be done. After that, reports are best effort: a failed
// report is logged and polling carries on. Reports honor the task's context, so a shutdown is not held waiting on the network.
//
// A poll cut short because ctx was canceled is a shutdown, not a failure: it is neither counted against allowedFailures nor reported,
// and Start returns the context error. A context error that pollFn produces on its own while ctx is still live (for instance a timed
// out request inside the poll) is a real failure and is counted and reported like any other.
type PollingRunnable struct {
	name string

	pollFn       PollFunc
	pollDuration time.Duration

	allowedFailures int
	currentFailures int

	healthClient healthchecksio.HealthClient
	healthSlug   string

	logger *log.Logger
}

var _ runner.Task = (*PollingRunnable)(nil)

func NewPolling(
	name string,
	pollFn PollFunc,
	pollDuration time.Duration,
	healthChecksApiKey string,
	healthChecksPingKey string,
	healthSlug string,
	allowedFailures int,
	logger *log.Logger,
) *PollingRunnable {
	// Create a health client. The check expects a ping within twice the poll interval, so one slow or failed poll does not trip it.
	healthClient := healthchecksio.NewHealthClient(
		logger,
		healthChecksApiKey,
		healthChecksPingKey,
		true, // create new checks
		healthcheckTimeout(pollDuration),
		healthcheckGracePeriod,
	)

	return NewPollingWithHealthClient(name, pollFn, pollDuration, healthClient, healthSlug, allowedFailures, logger)
}

// Twice the poll interval, and never below the minimum healthchecks.io accepts
func healthcheckTimeout(pollDuration time.Duration) time.Duration {
	return max(2*pollDuration, minHealthcheckTimeout)
}

// Like NewPolling, but reports to the given health client rather than creating one
func NewPollingWithHealthClient(
	name string,
	pollFn PollFunc,
	pollDuration time.Duration,
	healthClient healthchecksio.HealthClient,
	healthSlug string,
	allowedFailures int,
	logger *log.Logger,
) *PollingRunnable {
	p := &PollingRunnable{
		name: name,

		pollFn:       pollFn,
		pollDuration: pollDuration,

		allowedFailures: allowedFailures,
		currentFailures: 0,

		healthClient: healthClient,
		healthSlug:   healthSlug,

		logger: logger.With("module", "polling_runnable", "name", name),
	}

	return p
}

/** runner.Runnable */

func (p *PollingRunnable) Name() string {
	return fmt.Sprintf("polling %s", p.name)
}

func (p *PollingRunnable) Start(ctx context.Context) error {
	// Register the healthcheck before anything else. If that cannot be done there is no point running: the check is what makes this
	// task's health visible.
	err := p.healthClient.UpsertCheck(ctx, p.healthSlug)
	if err != nil {
		return fmt.Errorf("unable to upsert healthcheck: %w", err)
	}

	// Poll indefinitely
	for {
		// Generate a trace id and log startup
		traceId := traceid.NewTraceId()
		logger := p.logger.With("trace_id", traceId)
		logger.Info("starting to poll")

		// Run one iteration
		err := p.pollFn(ctx, traceId)

		// If the context was canceled while polling, this is a shutdown rather than a result. Don't count it or report it, just stop.
		if ctx.Err() != nil {
			logger.Info("context canceled during poll, shutting down", "err", ctx.Err())
			return ctx.Err()
		}

		// Log and inform healthchecks
		p.processRunResult(ctx, err, traceId)

		// Determine the run time
		nextRunDelay := p.pollDuration
		if err != nil {
			nextRunDelay = 30 * time.Second
			logger.Warn("task failed, will rerun in 30s due to failure", "error", err)
		}

		// Wait for next run
		select {
		case <-ctx.Done():
			logger.Info("context canceled while waiting for the next poll, shutting down", "err", ctx.Err())
			return ctx.Err()
		case <-time.After(nextRunDelay):
			// Intentional no-op
		}
	}
}

func (p *PollingRunnable) Cleanup(ctx context.Context) error {
	// Intentional no-op
	p.logger.Debug("polling runner got cleanup call")
	return nil
}

/** Helpers */

// Logs and sends the result. The report honors ctx, so a shutdown that arrives mid-report abandons it rather than waiting on the network.
func (p *PollingRunnable) processRunResult(ctx context.Context, result error, traceId traceid.TraceId) {
	logger := p.logger.With("trace_id", traceId)

	var healthchecksErr error
	if result == nil {
		p.currentFailures = 0
		healthchecksErr = p.healthClient.SendSuccess(ctx, p.healthSlug)
		logger.Info("successfully completed polling task")
	} else {
		p.currentFailures++
		logger.Warn("task failed", "current_failures", p.currentFailures, "allowed_failures", p.allowedFailures, "error", result)

		if p.currentFailures > p.allowedFailures {
			logger.Error("sending failure signal", "error", result)
			healthchecksErr = p.healthClient.SendFailure(ctx, p.healthSlug)
		} else {
			logger.Info("sending success since there is an allowable amount of failures")
			healthchecksErr = p.healthClient.SendSuccess(ctx, p.healthSlug)
		}
	}

	if healthchecksErr != nil {
		if ctx.Err() != nil {
			logger.Info("shutdown interrupted the report to healthchecks", "error", healthchecksErr)
		} else {
			logger.Error("unable to report to healthchecks, continuing anyway", "error", healthchecksErr)
		}
	}
}
