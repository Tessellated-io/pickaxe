package task_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/fractal/core/log"
	"github.com/tessellated-io/fractal/core/runner"
	"github.com/tessellated-io/fractal/core/runner/task"
)

const (
	taskTimeout = 100 * time.Millisecond
	gracePeriod = 100 * time.Millisecond
)

// Silent, like the runner package: a chatty logger buries the failing assertion when a test in this package fails
var logger = log.NewLogger("silent")

func TestTimedRunnable_ReturnsNilAfterTimeout(t *testing.T) {
	// Run fn will return nil after timeout
	runFn := func(ctx context.Context) error {
		<-ctx.Done()
		return nil
	}
	wrapped := newRunnable(runFn)
	timed, err := task.NewTimed(wrapped, taskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Run timed runnable
	runStart := time.Now()
	ctx := t.Context()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// err should be nil
	assert.Nil(t, err)

	// And task should have run for at least the task duration
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), taskTimeout)
}

func TestTimedRunnable_ReturnsNilImmediately(t *testing.T) {
	// Run fn will return nil immediately
	runFn := func(ctx context.Context) error {
		return nil
	}
	wrapped := newRunnable(runFn)
	timed, err := task.NewTimed(wrapped, taskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Run timed runnable
	runStart := time.Now()
	ctx := t.Context()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// err should be nil
	assert.Nil(t, err)

	// And task should have run for at least the task duration
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), taskTimeout)
}

func TestTimedRunnable_ReturnsErrAfterTimeout(t *testing.T) {
	// Run fn will return err after timeout
	runErr := errors.New("timed-unit-test-err")
	runFn := func(ctx context.Context) error {
		time.Sleep(taskTimeout / 2)
		return runErr
	}
	wrapped := newRunnable(runFn)
	timed, err := task.NewTimed(wrapped, taskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Run timed runnable
	runStart := time.Now()
	ctx := t.Context()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// err should be the run err
	assert.NotNil(t, err)
	assert.ErrorIs(t, err, runErr)

	// And task should have run for at least the task duration
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), taskTimeout)
}

func TestTimedRunnable_ReturnsErrImmediately(t *testing.T) {
	// Run fn will return err immediately
	runErr := errors.New("timed-unit-test-err")
	runFn := func(ctx context.Context) error {
		return runErr
	}
	wrapped := newRunnable(runFn)
	timed, err := task.NewTimed(wrapped, taskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Run timed runnable
	runStart := time.Now()
	ctx := t.Context()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// err should be the run err
	assert.NotNil(t, err)
	assert.ErrorIs(t, err, runErr)

	// And task should have run for at least the task duration
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), taskTimeout)
}

func TestTimedRunnable_TaskExpiresAfterGracePeriod(t *testing.T) {
	// Run fn will run for 2x what it should
	runFn := func(ctx context.Context) error {
		time.Sleep(2 * (taskTimeout + gracePeriod))
		return errors.New("this error should be swallowed")
	}
	wrapped := newRunnable(runFn)
	timed, err := task.NewTimed(wrapped, taskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Run timed runnable
	runStart := time.Now()
	ctx := t.Context()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// err should be exactly the expired grace period err, since callers may compare against it directly
	assert.Equal(t, task.ErrGracePeriodExpired, err)

	// And task should have run for at least the task duration PLUS the grace period
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), taskTimeout+gracePeriod)
}

// Canceling the parent context is an ordinary shutdown, not an expired grace period. Start should shut the wrapped task down, wait
// for its cleanup, and return nil without waiting out the task timeout.
func TestTimedRunnable_ParentCancellation_ShutsDownCleanly(t *testing.T) {
	// Wrapped task runs until canceled and records that it was cleaned up
	var cleanedUp atomic.Bool
	runFn := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}
	cleanupFn := func(ctx context.Context) error {
		cleanedUp.Store(true)
		return nil
	}
	wrapped := newRunnableWithCleanup(runFn, cleanupFn)

	// Use a task timeout far longer than the test, so only cancellation can end the task
	longTaskTimeout := 10 * time.Second
	timed, err := task.NewTimed(wrapped, longTaskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Cancel the parent context shortly after starting
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		time.Sleep(taskTimeout / 2)
		cancel()
	}()

	// Run timed runnable
	runStart := time.Now()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// A clean shutdown is not an error
	assert.NoError(t, err)

	// The wrapped task must have been cleaned up before Start returned
	assert.True(t, cleanedUp.Load(), "wrapped task was not cleaned up before Start returned")

	// And Start should have returned on cancellation rather than waiting out the task timeout
	assert.Less(t, runEnd.Sub(runStart), time.Second)
}

// If the parent context is canceled and the wrapped task refuses to stop, Start must still return once the wrapped runner gives up
// on it, rather than hanging on shutdown. That is reported with the runner's error, not as an expired grace period, which only applies
// to the task timeout.
func TestTimedRunnable_ParentCancellation_HungTaskStillReturns(t *testing.T) {
	// Wrapped task ignores its context and only exits when the test releases it
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	runFn := func(ctx context.Context) error {
		<-release
		return nil
	}
	wrapped := newRunnable(runFn)

	// Use a task timeout far longer than the test, so only cancellation can end the task
	longTaskTimeout := 10 * time.Second
	timed, err := task.NewTimed(wrapped, longTaskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Cancel the parent context shortly after starting
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		time.Sleep(taskTimeout / 2)
		cancel()
	}()

	// Run timed runnable
	runStart := time.Now()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// The wrapped runner reports the hung task. It is not the grace period expiring, which only applies to the task timeout.
	assert.ErrorIs(t, err, runner.ErrTaskDidNotStop)
	assert.NotErrorIs(t, err, task.ErrGracePeriodExpired)

	// Start should have given the task the grace period to stop, then returned well before the task timeout
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), gracePeriod)
	assert.Less(t, runEnd.Sub(runStart), time.Second)
}

// A wrapped task that runs a runner of its own returns that runner's error when the inner task hangs, and that error wraps
// runner.ErrTaskDidNotStop just like a hang of the wrapped task itself would. Before the task timeout, it is the wrapped task's own
// error and must not be mistaken for Timed's grace period expiring: Timed waits out the task timeout and returns it, as it does for any
// other error.
func TestTimedRunnable_NestedHangBeforeTimeout_ReturnsTheWrappedTasksError(t *testing.T) {
	// The inner task ignores its context and only exits when the test releases it
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	inner := newRunnable(func(ctx context.Context) error {
		<-release
		return nil
	})

	// The wrapped task runs the inner task under a runner with a deadline well inside the task timeout, so the inner runner tells its task
	// to stop and gives up on it while Timed's own timeout is still live
	innerTimeout := taskTimeout / 5
	runFn := func(ctx context.Context) error {
		innerRunner, err := runner.NewRunnerWithTask(inner, innerTimeout, logger)
		if err != nil {
			return err
		}

		innerCtx, cancel := context.WithTimeout(ctx, innerTimeout)
		defer cancel()
		return innerRunner.Run(innerCtx)
	}
	wrapped := newRunnable(runFn)
	timed, err := task.NewTimed(wrapped, taskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Run timed runnable
	runStart := time.Now()
	ctx := t.Context()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// The inner runner's error is returned as the wrapped task's own. Only the task timeout can expire the grace period, and it never fired.
	assert.ErrorIs(t, err, runner.ErrTaskDidNotStop)
	assert.NotErrorIs(t, err, task.ErrGracePeriodExpired)

	// And Timed ran for the task duration before returning the error, as it does for any other error
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), taskTimeout)
}

// After the task timeout, a runner nested inside the wrapped task that gives up on a hung inner task is the wrapped task failing to
// stop in time, and is reported as an expired grace period just like a direct hang.
func TestTimedRunnable_NestedHangAfterTimeout_IsAnExpiredGracePeriod(t *testing.T) {
	// The inner task ignores its context and only exits when the test releases it
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	inner := newRunnable(func(ctx context.Context) error {
		<-release
		return nil
	})

	// The wrapped task runs the inner task under a runner with no deadline of its own, so the inner runner is only told to stop when the
	// task timeout cancels the wrapped task. Its cleanup timeout is shorter than the grace period, so it gives up on the hung inner task
	// and the wrapped task returns its error inside the grace period.
	runFn := func(ctx context.Context) error {
		innerRunner, err := runner.NewRunnerWithTask(inner, gracePeriod/4, logger)
		if err != nil {
			return err
		}
		return innerRunner.Run(ctx)
	}
	wrapped := newRunnable(runFn)
	timed, err := task.NewTimed(wrapped, taskTimeout, gracePeriod, logger)
	require.NoError(t, err)

	// Run timed runnable
	runStart := time.Now()
	ctx := t.Context()
	err = timed.Start(ctx)
	runEnd := time.Now()

	// err should be exactly the expired grace period err, since callers may compare against it directly
	assert.Equal(t, task.ErrGracePeriodExpired, err)

	// And the task timeout is what told the task to stop
	assert.GreaterOrEqual(t, runEnd.Sub(runStart), taskTimeout)
}

func TestNewTimed_RejectsNonPositiveDurations(t *testing.T) {
	wrapped := newRunnable(func(ctx context.Context) error {
		return nil
	})

	badConfigs := []struct {
		name        string
		taskTimeout time.Duration
		gracePeriod time.Duration
	}{
		{"zero task timeout", 0, gracePeriod},
		{"negative task timeout", -1 * time.Second, gracePeriod},
		{"zero grace period", taskTimeout, 0},
		{"negative grace period", taskTimeout, -1 * time.Second},
	}

	for _, badConfig := range badConfigs {
		t.Run(badConfig.name, func(t *testing.T) {
			timed, err := task.NewTimed(wrapped, badConfig.taskTimeout, badConfig.gracePeriod, logger)
			assert.Error(t, err)
			assert.Nil(t, timed)
		})
	}
}

// Helpers

type unitTestRunnable struct {
	runFn     func(context.Context) error
	cleanupFn func(context.Context) error
}

var _ runner.Task = (*unitTestRunnable)(nil)

func newRunnable(runFn func(context.Context) error) *unitTestRunnable {
	return newRunnableWithCleanup(runFn, nil)
}

func newRunnableWithCleanup(runFn, cleanupFn func(context.Context) error) *unitTestRunnable {
	r := &unitTestRunnable{
		runFn:     runFn,
		cleanupFn: cleanupFn,
	}
	return r
}

func (r *unitTestRunnable) Name() string {
	return "unit test runnable"
}

func (r *unitTestRunnable) Start(ctx context.Context) error {
	return r.runFn(ctx)
}

func (r *unitTestRunnable) Cleanup(ctx context.Context) error {
	if r.cleanupFn == nil {
		return nil
	}
	return r.cleanupFn(ctx)
}
