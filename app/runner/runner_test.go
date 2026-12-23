package runner_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/fractal/core/runner"
)

// Test that run and cleanup are always called
func TestRunner_CallsCorrectFns(t *testing.T) {
	ctx := t.Context()

	// Iterate each test config
	for _, testConfig := range runnerTestConfigs {
		// Create a runner
		runner, err := runner.NewRunner(testConfig.name, testConfig.runFn, testConfig.cleanupFn, cleanupTimeout, logger)
		assert.NoError(t, err)

		// Capture current values of run/cleanup
		initialRunCount := runCallCount.Load()
		initialCleanupCount := cleanupCallCount.Load()

		// Fork context and cancel after 1s to trigger shutdown
		runnerCtx, cancel := context.WithTimeout(ctx, cancelTimeout)
		defer cancel()

		// Run the runner
		_ = runner.Run(runnerCtx)

		// Assert that cleanup and run count incremented as expected
		assert.Equal(t, initialRunCount+1, runCallCount.Load(), fmt.Sprintf("%s: run did not seem to be called", testConfig.name))
		assert.Equal(t, initialCleanupCount+1, cleanupCallCount.Load(), fmt.Sprintf("%s: cleanup did not seem to be called", testConfig.name))
	}
}

// Test that the right errors are returned from running
func TestRunner_Errors(t *testing.T) {
	ctx := t.Context()

	// Iterate each test config
	for _, testConfig := range runnerTestConfigs {
		// Create a runner
		runner, err := runner.NewRunner(testConfig.name, testConfig.runFn, testConfig.cleanupFn, cleanupTimeout, logger)
		assert.NoError(t, err)

		// Fork context and cancel after 1s to trigger shutdown
		runnerCtx, cancel := context.WithTimeout(ctx, cancelTimeout)
		defer cancel()

		// Run the runner
		err = runner.Run(runnerCtx)

		// Assert that the err is as expected
		assert.ErrorIs(t, err, testConfig.expectedErr, fmt.Sprintf("%s: unexpected error value", testConfig.name))
	}
}

func TestRunner_ShutsDownWithContext(t *testing.T) {
	// Create a runner that runs indefinitely
	runner, err := runner.NewRunner("unit-test", indefiniteRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)

	// Fork context to have a cancel
	ctx := t.Context()
	runnerCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the runner async
	wg := &sync.WaitGroup{}
	wg.Add(1)
	go func() {
		err := runner.Run(runnerCtx)
		assert.Nil(t, err)
		wg.Done()
	}()

	// Cancel context after 2 secs
	go func() {
		time.Sleep(cancelTimeout)
		cancel()
	}()

	// Wait for runner to exit
	wg.Wait()

	// Assert that cleanup and run count incremented as expected
	assert.Equal(t, initialRunCount+1, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+1, cleanupCallCount.Load())
}

func TestRunner_ShutsDownWithError(t *testing.T) {
	ctx := t.Context()

	// Run func that will error after 2s
	runnerErr := errors.New("run fn unit test error")
	runFn := func(ctx context.Context) error {
		// Increment run call count
		runCallCount.Add(1)

		time.Sleep(cancelTimeout)
		return runnerErr
	}

	// Create a runner that will will fail in the run fn
	runner, err := runner.NewRunner("unit-test", runFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the runner async
	wg := &sync.WaitGroup{}
	wg.Add(1)
	go func() {
		err := runner.Run(ctx)
		assert.NotNil(t, err)
		wg.Done()
	}()
	// Wait for runner to exit
	wg.Wait()

	// Assert that cleanup and run count incremented as expected
	assert.Equal(t, initialRunCount+1, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+1, cleanupCallCount.Load())
}

// Shutdown on a signal is covered in signals_test.go, which drives the shared signal listener through fakes and, for real signal
// delivery, a child process. Nothing here sends a signal to the test process itself.

// The cleanup timeout must be positive: zero or negative would make every cleanup time out the instant it started
func TestNewRunner_RejectsNonPositiveCleanupTimeout(t *testing.T) {
	for _, badTimeout := range []time.Duration{0, -time.Second} {
		r, err := runner.NewRunner("unit-test", successfulRunFn, successfulCleanupFn, badTimeout, logger)
		assert.Error(t, err, "cleanup timeout %v", badTimeout)
		assert.Nil(t, r, "cleanup timeout %v", badTimeout)
	}
}

// This tests that if a runner shuts down due to a task returning a context cancellation at the global level, runner will sanitize to nil
func TestRunner_HandlesContextCancellation(t *testing.T) {
	ctx, cancelFn := context.WithCancel(t.Context())
	defer cancelFn()

	// Create a runner that runs until context is canceled and run it, capturing the error
	runner, err := runner.NewRunner("unit-test", indefiniteRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)

	wg := &sync.WaitGroup{}
	wg.Add(1)
	go func() {
		defer wg.Done()

		// Capture error
		err = runner.Run(ctx)
	}()

	// Cancel context (should shut down runner)
	cancelFn()

	// Wait for runner to finish
	wg.Wait()

	// Error should sanitize to nil
	assert.Nil(t, err)
}

// We want to make sure we don't sanitize a timeout for an http error in an underlying task. This tests that as long as the runner's context
// is still alive, it will actually report context errors
func TestRunner_HandlesContextCancellation_ReportsSubContextsCorrectly(t *testing.T) {
	ctx := t.Context()

	// Create a runner that runs until context is canceled and run it, capturing the error
	problematicContextRunFn := func(ctx context.Context) error {
		// Fork context, cancel and return an error
		// The parent context for running this fn is still alive
		forked, cancel := context.WithCancel(ctx)
		cancel()
		return forked.Err()
	}
	runner, err := runner.NewRunner("unit-test", problematicContextRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)

	// Run it
	err = runner.Run(ctx)

	// Error should plumb back correctly
	assert.NotNil(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

// The task's context is derived from the caller's, so values set on the caller's context are visible to the task
func TestRunner_TaskContextInheritsValues(t *testing.T) {
	type ctxKey struct{}
	ctx := context.WithValue(t.Context(), ctxKey{}, "inherited")

	// Task records the value it sees
	var seen string
	runFn := func(ctx context.Context) error {
		seen, _ = ctx.Value(ctxKey{}).(string)
		return nil
	}
	runner, err := runner.NewRunner("unit-test", runFn, noopCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	// Run it
	err = runner.Run(ctx)

	// Should have run cleanly and seen the value
	assert.NoError(t, err)
	assert.Equal(t, "inherited", seen)
}

// Once a runner is asked to stop, Cleanup runs right away, while Start may still be winding down. Tasks must tolerate the two running
// concurrently, and this pins that contract.
func TestRunner_CleanupRunsWhileStartIsStillReturning(t *testing.T) {
	// Start does not return until the test releases it, even after it is canceled
	release := make(chan struct{})
	startFn := func(ctx context.Context) error {
		<-ctx.Done()
		<-release
		return ctx.Err()
	}
	cleanupCalled := make(chan struct{}, 1)
	cleanupFn := func(ctx context.Context) error {
		cleanupCalled <- struct{}{}
		return nil
	}
	r, err := runner.NewRunner("unit-test", startFn, cleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- r.Run(ctx)
	}()

	// Ask the runner to stop. Cleanup must be called while Start is still blocked.
	cancel()
	select {
	case <-cleanupCalled:
	case <-time.After(cleanupTimeout / 2):
		t.Fatal("cleanup was not called while Start was still running")
	}

	// Now let Start return, and the shutdown is clean
	close(release)
	assert.NoError(t, <-resultCh)
}

// The task's context carries the caller's deadline. When it passes, the task is stopped and its context error is sanitized.
func TestRunner_TaskContextInheritsDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), cancelTimeout)
	defer cancel()
	parentDeadline, ok := ctx.Deadline()
	require.True(t, ok)

	// Task records the deadline it sees, then runs until it is stopped
	var taskDeadline time.Time
	var taskHasDeadline bool
	runFn := func(ctx context.Context) error {
		taskDeadline, taskHasDeadline = ctx.Deadline()
		<-ctx.Done()
		return ctx.Err()
	}
	runner, err := runner.NewRunner("unit-test", runFn, noopCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	// Run it
	err = runner.Run(ctx)

	// The deadline passing is a shutdown, not a failure, and the task saw the caller's deadline
	assert.NoError(t, err)
	assert.True(t, taskHasDeadline)
	assert.Equal(t, parentDeadline, taskDeadline)
}

// Because the task's context is a child of the runner's, the task can observe a cancellation and return a context error before the
// runner has handled the cancellation itself. That ordering must also be a clean exit. Repeated to cover both orderings.
func TestRunner_SanitizesContextErrorWhenTaskExitsDuringShutdown(t *testing.T) {
	runFn := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}

	for i := 0; i < 50; i++ {
		ctx, cancel := context.WithCancel(t.Context())
		runner, err := runner.NewRunner("unit-test", runFn, noopCleanupFn, cleanupTimeout, logger)
		require.NoError(t, err)

		// Run it, then cancel as soon as it is running
		resultCh := make(chan error, 1)
		go func() {
			resultCh <- runner.Run(ctx)
		}()
		cancel()

		assert.NoError(t, <-resultCh, "iteration %d", i)
	}
}

// A task that ignores cancellation is abandoned once the cleanup timeout passes, and Run reports it with ErrTaskDidNotStop
func TestRunner_ReportsTaskThatDoesNotStop(t *testing.T) {
	// Task ignores its context and only exits when the test releases it
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	runFn := func(ctx context.Context) error {
		<-release
		return nil
	}
	r, err := runner.NewRunner("unit-test", runFn, noopCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	// Run it, then cancel
	ctx, cancel := context.WithCancel(t.Context())
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- r.Run(ctx)
	}()
	cancelStart := time.Now()
	cancel()

	// Run should give the task the cleanup timeout to stop, then give up and say so
	err = <-resultCh
	assert.ErrorIs(t, err, runner.ErrTaskDidNotStop)
	assert.GreaterOrEqual(t, time.Since(cancelStart), cleanupTimeout)
}

// The cleanup timeout bounds cleanup and the wait for the task together, so when cleanup uses up the whole budget the wait has none
// left. A task that had already stopped must still be reported by its result rather than as hung. Repeated because without the
// tie-break the select picked at random between the expired budget and the waiting result.
func TestRunner_TaskThatStoppedIsNotReportedHungWhenCleanupTimesOut(t *testing.T) {
	// Task stops as soon as it is canceled
	runFn := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}

	// Cleanup ignores its context and only returns when the test releases it, so it always times out
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	cleanupFn := func(ctx context.Context) error {
		<-release
		return nil
	}

	for i := 0; i < 20; i++ {
		r, err := runner.NewRunner("unit-test", runFn, cleanupFn, 20*time.Millisecond, logger)
		require.NoError(t, err)

		// Run it, then cancel
		ctx, cancel := context.WithCancel(t.Context())
		resultCh := make(chan error, 1)
		go func() {
			resultCh <- r.Run(ctx)
		}()
		cancel()

		// The failure is the cleanup timing out. The task stopped and must not be reported as hung.
		err = <-resultCh
		assert.ErrorIs(t, err, runner.ErrCleanupTimedOut, "iteration %d", i)
		assert.NotErrorIs(t, err, runner.ErrTaskDidNotStop, "iteration %d", i)
	}
}

// A cleanup that ignores its context is abandoned once the cleanup timeout passes, and Run reports it with ErrCleanupTimedOut. That is
// not a context error, even though it is the cleanup context's deadline that passed: see the nested runner test below for why.
func TestRunner_ReportsCleanupThatDoesNotFinish(t *testing.T) {
	// Cleanup ignores its context and only returns when the test releases it
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	cleanupFn := func(ctx context.Context) error {
		<-release
		return nil
	}
	r, err := runner.NewRunner("unit-test", successfulRunFn, cleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	// The task finishes on its own, then cleanup runs and never returns
	runStart := time.Now()
	err = r.Run(t.Context())

	// Run should give cleanup the cleanup timeout, then give up and say so, with an error that does not read as a context error
	assert.ErrorIs(t, err, runner.ErrCleanupTimedOut)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, context.Canceled)
	assert.GreaterOrEqual(t, time.Since(runStart), cleanupTimeout)
}

// Runners nest: a task's Start often runs a runner of its own, as the README's sub-runner examples do. Once the enclosing runner has
// been asked to stop, it treats a context error from its task as a clean exit. So if the inner runner reported a cleanup timeout as
// context.DeadlineExceeded, the outer runner would sanitize it away and report a clean shutdown while a cleanup one level down had
// actually failed. The outer runner must report it.
func TestRunner_ReportsCleanupTimeoutOfNestedRunner(t *testing.T) {
	// Inner task stops as soon as it is canceled, but its cleanup ignores its context and only returns when the test releases it
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	innerRunFn := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}
	innerCleanupFn := func(ctx context.Context) error {
		<-release
		return nil
	}
	inner, err := runner.NewRunner("inner", innerRunFn, innerCleanupFn, cleanupTimeout/4, logger)
	require.NoError(t, err)

	// The outer task is the inner runner. The outer cleanup timeout comfortably covers the inner one, so the inner runner returns in
	// time and the outer runner reports whatever it returned rather than a hung task.
	outerRunFn := func(ctx context.Context) error {
		return inner.Run(ctx)
	}
	outer, err := runner.NewRunner("outer", outerRunFn, noopCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	// Run it, then cancel. The shutdown reaches the inner runner through the outer task's context.
	ctx, cancel := context.WithCancel(t.Context())
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- outer.Run(ctx)
	}()
	cancel()

	// The inner cleanup timed out. That must come out of the outer runner as a failure, not be sanitized to a clean shutdown.
	err = <-resultCh
	assert.ErrorIs(t, err, runner.ErrCleanupTimedOut)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, runner.ErrTaskDidNotStop)
}

// When both the task and its cleanup fail, the returned error reports both: the task error first, and errors.Is matches either
func TestRunner_ReportsBothTaskAndCleanupErrors(t *testing.T) {
	r, err := runner.NewRunner("unit-test", failingRunFn, failingCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	err = r.Run(t.Context())

	assert.ErrorIs(t, err, errFailingRun)
	assert.ErrorIs(t, err, errFailingCleanup)
	assert.ErrorContains(t, err, errFailingRun.Error())
	assert.ErrorContains(t, err, errFailingCleanup.Error())
}

// The same holds when the task is the one that did not stop: a cleanup failure alongside it is reported too
func TestRunner_ReportsCleanupErrorAlongsideTaskThatDoesNotStop(t *testing.T) {
	// Task ignores its context and only exits when the test releases it
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	runFn := func(ctx context.Context) error {
		<-release
		return nil
	}
	r, err := runner.NewRunner("unit-test", runFn, failingCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	// Run it, then cancel
	ctx, cancel := context.WithCancel(t.Context())
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- r.Run(ctx)
	}()
	cancel()

	err = <-resultCh
	assert.ErrorIs(t, err, runner.ErrTaskDidNotStop)
	assert.ErrorIs(t, err, errFailingCleanup)
}

// A cleanup fn that does nothing, for tests that do not care about the shared counters
func noopCleanupFn(ctx context.Context) error {
	return nil
}
