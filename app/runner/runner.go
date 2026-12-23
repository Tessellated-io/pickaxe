package runner

import (
	"context"
	"errors"
	"fmt"
	"time"

	corecontext "github.com/tessellated-io/fractal/core/context"
	"github.com/tessellated-io/fractal/core/log"
)

// Returned, wrapped, by Run when a task that was told to stop has not returned by the end of the cleanup timeout. The task's goroutine
// is abandoned at that point.
var ErrTaskDidNotStop = errors.New("task did not stop within the cleanup timeout")

// Returned, wrapped, by Run when the cleanup fn has not returned by the end of the cleanup timeout. The cleanup goroutine is abandoned
// at that point.
//
// This is deliberately not a context error, even though it is the cleanup context's deadline that passed. Runners nest (a task often runs
// a runner of its own), and a runner that has been asked to stop treats a context error from its task as a clean exit. Were a cleanup
// timeout reported as context.DeadlineExceeded, an enclosing runner would sanitize it away and a failed cleanup one level down would be
// reported as a clean shutdown.
var ErrCleanupTimedOut = errors.New("cleanup did not finish within the cleanup timeout")

// Runner nicely runs an async task until:
// - The given context is canceled or its deadline passes
// - A shutdown signal (SIGINT or SIGTERM) is received
// - The runFn returns (error or otherwise)
//
// At this point, the cleanupFn is called to cleanup resources. When the runner is asked to stop, cleanupFn is called immediately, without
// waiting for runFn to return, so the two run concurrently. cleanupFn gets its own context bounded by cleanupTimeout, which also bounds
// the wait for runFn to return afterwards. A cleanupFn that has not returned by then is abandoned with ErrCleanupTimedOut, and a runFn
// that has not is abandoned with ErrTaskDidNotStop.
//
// The task's context is derived from the given context, so it carries the caller's values and deadline, and it is canceled as soon as
// the runner is asked to stop.
//
// All runners in a process share one signal listener. The first shutdown signal asks every running runner to stop; a second one
// terminates the process immediately (unless the process has a signal listener of its own), so a cleanup that hangs can always be
// escaped. A runner started after the first signal, for instance from a cleanup fn, is not canceled by it. See signals.go.
//
// Runners return errors only if the runFn fails. Specifically:
//   - context cancellation or deadline: logs event, returns nil
//   - shutdown signal: logs event, returns nil
//   - runFn returns a context error after the runner was asked to stop: treated as a clean exit, returns nil
//   - runFn returns otherwise: logs error if occurred, returns error
//   - cleanup errors: returned when run exited cleanly; when both run and cleanup fail, the returned error wraps both, run error first,
//     and errors.Is matches either
//   - cleanup does not return within the cleanup timeout: returns ErrCleanupTimedOut, wrapped, which is not a context error
type runner struct {
	taskName string

	runFn     RunnerRunFn
	cleanupFn RunnerCleanupFn

	cleanupTimeout time.Duration

	logger *log.Logger
}

var _ Runner = (*runner)(nil)

func NewRunner(
	taskName string,
	runFn RunnerRunFn,
	cleanupFn RunnerCleanupFn,
	cleanupTimeout time.Duration,
	logger *log.Logger,
) (Runner, error) {
	if cleanupTimeout <= time.Duration(0) {
		return nil, fmt.Errorf("cleanup timeout must be positive")
	}

	runner := &runner{
		taskName: taskName,

		runFn:     runFn,
		cleanupFn: cleanupFn,

		cleanupTimeout: cleanupTimeout,

		logger: logger.With("module", "runner", "task", taskName),
	}

	return runner, nil
}

func NewRunnerWithTask(
	runnable Task,
	cleanupTimeout time.Duration,
	logger *log.Logger,
) (Runner, error) {
	return NewRunner(runnable.Name(), runnable.Start, runnable.Cleanup, cleanupTimeout, logger)
}

func (r *runner) Name() string {
	return r.taskName
}

func (r *runner) Run(ctx context.Context) error {
	// Fork the runner context: canceled by the caller, or by the first shutdown signal the process receives. Every runner shares one
	// signal listener, see signals.go.
	runnerCtx, release := sharedSignalRoot.derive(ctx)
	defer release()

	// Fork a context for the task from the runner context, so the task inherits the caller's values and deadline and is canceled as
	// soon as the runner is asked to stop, whether by the caller or by a signal.
	//
	// NOTE: This means the task can observe the cancellation at the same moment we do and return a context error before we have handled
	// the shutdown ourselves. Both exit paths below treat a context error from the task as a clean exit once runnerCtx is done.
	taskCtx, cancelTaskCtx := context.WithCancel(runnerCtx)
	defer cancelTaskCtx()

	// Run the task asynchronously
	taskErrCh := make(chan error, 1)
	go func() {
		taskErrCh <- r.runFn(taskCtx)
	}()
	r.logger.Debug("started to asynchronously run task")

	// Wait for:
	// 1. The runner context to be done (caller canceled it, its deadline passed, or a signal arrived)
	// 2. The task to return
	select {
	case <-runnerCtx.Done():
		// The task context is a child of runnerCtx, so the task has already been told to stop
		r.logger.Info("runner context done, task context canceled with it", "cause", context.Cause(runnerCtx))

		// Run cleanup and wait for the task to finish
		return r.cleanupAndWaitForTaskToFinish(taskErrCh)
	case taskErr := <-taskErrCh:
		// If the runner context is done, the task returned because it was told to stop and a context error is a clean exit. Otherwise
		// the task exited on its own, and a context error came from something inside the task and is a real failure.
		if runnerCtx.Err() != nil {
			taskErr = r.sanitizeStoppedTaskError(taskErr)
		}

		if taskErr == nil {
			r.logger.Info("task exited cleanly")
		} else {
			r.logger.Error("task exited with error", "error", taskErr)
		}

		// Task completed, simply run cleanup
		return r.cleanupCompletedTask(taskErr)
	}
}

// Cleanup a still running task and wait for it to shutdown
func (r *runner) cleanupAndWaitForTaskToFinish(taskErrCh <-chan error) error {
	// Fork a context for the cleanup time. It bounds cleanup and the wait for the task together.
	cleanupCtx, cancel := context.WithTimeout(context.Background(), r.cleanupTimeout)
	defer cancel()

	// Run cleanup
	cleanupErr := r.cleanup()

	// Wait for the task to return, or the budget to run out
	select {
	case err := <-taskErrCh:
		return r.resolveStoppedTask(err, cleanupErr)
	case <-cleanupCtx.Done():
		// The budget ran out, possibly while cleanup was still running. If the task's result is already here, the task stopped in
		// time and that result is what to report. Without this check the select above picks at random when both are ready.
		select {
		case err := <-taskErrCh:
			return r.resolveStoppedTask(err, cleanupErr)
		default:
		}

		// Task didn't return before the cleanup timeout. Abandon it.
		r.logger.Error("task did not stop within the cleanup timeout")
		return r.resolveError(ErrTaskDidNotStop, cleanupErr)
	}
}

// Resolves the result of a task that was told to stop and did
func (r *runner) resolveStoppedTask(taskErr, cleanupErr error) error {
	// It was told to stop, so a context error is a clean exit
	taskErr = r.sanitizeStoppedTaskError(taskErr)
	if taskErr == nil {
		r.logger.Info("task ended cleanly")
	} else {
		r.logger.Error("task completed with result", "error", taskErr)
	}

	return r.resolveError(taskErr, cleanupErr)
}

// Cleanup a task after it has finished
func (r *runner) cleanupCompletedTask(taskErr error) error {
	cleanupErr := r.cleanup()

	return r.resolveError(taskErr, cleanupErr)
}

// A task that was told to stop is allowed to return a context error. That is a clean exit rather than a failure, so it is sanitized to nil.
func (r *runner) sanitizeStoppedTaskError(err error) error {
	if corecontext.IsContextError(err) {
		r.logger.Info("stopped task returned a context error, sanitizing", "error", err)
		return nil
	}

	return err
}

func (r *runner) cleanup() error {
	r.logger.Info("cleaning up task")

	// Fork a context to respect cleanup timeout
	cleanupCtx, cancel := context.WithTimeout(context.Background(), r.cleanupTimeout)
	defer cancel()
	// Async run cleanup, plumb back error
	errCh := make(chan error, 1)
	go func() {
		errCh <- r.cleanupFn(cleanupCtx)
	}()

	// Wait for the cleanup fn to return, or the timeout
	select {
	case err := <-errCh:
		return r.reportCleanupResult(err)
	case <-cleanupCtx.Done():
		// Same tie-break as the wait for the task: a result that is already here beats the timeout
		select {
		case err := <-errCh:
			return r.reportCleanupResult(err)
		default:
		}

		// Reported with a dedicated error rather than cleanupCtx.Err(): a context error would be sanitized to a clean exit by an
		// enclosing runner that is itself stopping, see ErrCleanupTimedOut.
		r.logger.Error("cleanup timed out", "timeout", r.cleanupTimeout)
		return ErrCleanupTimedOut
	}
}

// Logs and returns the result of a cleanup fn that returned
func (r *runner) reportCleanupResult(err error) error {
	if err != nil {
		r.logger.Error("cleanup finished with error", "error", err)
	} else {
		r.logger.Info("task cleaned up without error")
	}

	return err
}

// Resolves the task's and the cleanup's errors into what Run returns. A task failure comes first, but a cleanup failure is never
// dropped: when both fail the returned error wraps both, and errors.Is matches either.
func (r *runner) resolveError(taskErr, cleanupErr error) error {
	switch {
	case taskErr != nil && cleanupErr != nil:
		return fmt.Errorf("task %s failed: %w; cleanup also failed: %w", r.Name(), taskErr, cleanupErr)
	case taskErr != nil:
		return fmt.Errorf("task %s failed: %w", r.Name(), taskErr)
	case cleanupErr != nil:
		return fmt.Errorf("unable to cleanup task %s: %w", r.Name(), cleanupErr)
	default:
		return nil
	}
}
