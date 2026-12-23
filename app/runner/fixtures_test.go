package runner_test

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/tessellated-io/fractal/core/log"
	"github.com/tessellated-io/fractal/core/runner"
)

// Global objects
var logger = log.NewLogger("silent")

// Errors
var (
	errFailingRun     = errors.New("simulated failure in run")
	errFailingCleanup = errors.New("simulated failure in cleanup")
)

// Counters
// Incremented each time a fn runs. Atomic because the multi runner tests run several of these fns concurrently.
var (
	runCallCount     atomic.Int64
	cleanupCallCount atomic.Int64
)

// Timeouts
var (
	successFailTimeout = 100 * time.Millisecond // Time to delay in success / fail functions
	cancelTimeout      = 200 * time.Millisecond // Time to wait before canceling an indefinite task
	cleanupTimeout     = 300 * time.Millisecond // Time for cleanup
)

// Functions which return failures or nil
var failingRunFn runner.RunnerRunFn = func(ctx context.Context) error {
	time.Sleep(successFailTimeout)

	runCallCount.Add(1)
	return errFailingRun
}

var successfulRunFn runner.RunnerRunFn = func(ctx context.Context) error {
	time.Sleep(successFailTimeout)

	runCallCount.Add(1)
	return nil
}

// Waits indefinitely until context is canceled
var indefiniteRunFn runner.RunnerRunFn = func(ctx context.Context) error {
	<-ctx.Done()

	runCallCount.Add(1)
	return ctx.Err()
}

var failingCleanupFn runner.RunnerRunFn = func(ctx context.Context) error {
	time.Sleep(successFailTimeout)

	cleanupCallCount.Add(1)
	return errFailingCleanup
}

var successfulCleanupFn runner.RunnerRunFn = func(ctx context.Context) error {
	time.Sleep(successFailTimeout)

	cleanupCallCount.Add(1)
	return nil
}

// This is a list of all combinations of run and cleanup fns
type runnerTestConfig struct {
	name string

	runFn     runner.RunnerRunFn
	cleanupFn runner.RunnerCleanupFn

	// Should be first of: runFnErr, cleanupFnErr, nil
	expectedErr error
}

var runnerTestConfigs = []*runnerTestConfig{
	// Both succeed
	{
		name:        "run/cleanup successful",
		runFn:       successfulRunFn,
		cleanupFn:   successfulCleanupFn,
		expectedErr: nil,
	},

	// Run fails
	{
		name:        "failing run",
		runFn:       failingRunFn,
		cleanupFn:   successfulCleanupFn,
		expectedErr: errFailingRun,
	},

	// Cleanup fails
	{
		name:        "failing cleanup",
		runFn:       successfulRunFn,
		cleanupFn:   failingCleanupFn,
		expectedErr: errFailingCleanup,
	},

	// Both fail
	{
		name:        "run/cleanup both fail",
		runFn:       failingRunFn,
		cleanupFn:   failingCleanupFn,
		expectedErr: errFailingRun, // run err should take precedent
	},
}
