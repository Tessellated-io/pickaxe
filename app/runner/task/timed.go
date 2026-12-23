package task

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/tessellated-io/fractal/core/log"
	"github.com/tessellated-io/fractal/core/runner"
)

var ErrGracePeriodExpired = errors.New("expired grace period")

// Runs a task UNTIL the timeout and returns any error that occurs. For instance, an error 1s into a 10s task, would hang for 10s then
// return the error.
//
// Once the task is told to stop, whether because the timeout passed or ctx was canceled, it gets gracePeriod to finish, including its
// cleanup. A task that refuses to stop after the timeout is reported with ErrGracePeriodExpired, so a task that hangs runs for
// (taskTimeout+gracePeriod) before Start returns.
//
// If ctx is canceled before the timeout, that is an ordinary shutdown rather than an expired grace period: Start returns once the task
// has finished cleaning up, nil if it shut down cleanly or the shutdown error otherwise. A task that refuses to stop on shutdown is
// reported with the runner's error, which wraps runner.ErrTaskDidNotStop.
//
// ErrGracePeriodExpired only ever follows the task timeout. A task that runs a runner of its own may return that runner's error when
// its inner task hangs, which also wraps runner.ErrTaskDidNotStop. Before the timeout, that is the task's own error and is returned once
// the timeout passes, like any other. After the timeout, it is the task failing to stop in time and is reported as ErrGracePeriodExpired,
// like a direct hang; the runner's error is logged.
type Timed struct {
	name string

	wrapped     runner.Task
	taskTimeout time.Duration // TODO: use duration.Duration?
	gracePeriod time.Duration

	logger *log.Logger
}

var _ runner.Task = (*Timed)(nil)

func NewTimed(
	wrapped runner.Task,
	taskTimeout time.Duration,
	gracePeriod time.Duration,
	logger *log.Logger,
) (*Timed, error) {
	if taskTimeout <= 0 {
		return nil, errors.New("task timeout must be positive")
	}
	if gracePeriod <= 0 {
		return nil, errors.New("grace period must be positive")
	}

	name := "timed_" + wrapped.Name()

	t := &Timed{
		name:        name,
		wrapped:     wrapped,
		taskTimeout: taskTimeout,
		gracePeriod: gracePeriod,
		logger:      logger.With("timed_runnable", name, "timeout", taskTimeout),
	}

	return t, nil
}

func (t *Timed) Name() string {
	return t.name
}

func (t *Timed) Start(ctx context.Context) error {
	t.logger.Info("timed runner starting")

	// Fork a context for the task. This ends at the task timeout, or earlier if ctx is canceled.
	taskCtx, taskCancel := context.WithTimeout(ctx, t.taskTimeout)
	defer taskCancel()

	// Wrap our task into a runner. We do this so that (1) cleanup is managed internally and (2) context errors are sanitized.
	//
	// The grace period is the runner's cleanup budget. Once the task is told to stop, whether because the task timeout passed or ctx was
	// canceled, the runner gives the task and its cleanup gracePeriod to finish and then gives up with runner.ErrTaskDidNotStop. That is
	// the only timer bounding a task that refuses to stop. There is deliberately no second timer here: an earlier version kept one of
	// the same length, and the two raced each other.
	wrappedRunner, err := runner.NewRunnerWithTask(t.wrapped, t.gracePeriod, t.logger)
	if err != nil {
		return fmt.Errorf("unable to create wrapped runner for timed: %w", err)
	}

	// Run the task. This returns when the task finishes on its own, when it has been told to stop and has stopped, or when the grace
	// period expires on a task that refuses to stop.
	t.logger.Info("timed task starting")
	err = wrappedRunner.Run(taskCtx)
	if errors.Is(err, runner.ErrTaskDidNotStop) && taskCtx.Err() != nil && ctx.Err() == nil {
		// Something was told to stop and had not by the end of its cleanup budget. That is an expired grace period only if the task timeout
		// is what told the task to stop: taskCtx has ended while ctx is still live. ErrGracePeriodExpired is returned bare, not wrapped,
		// since callers may compare against it directly.
		//
		// Otherwise it is the runner's error to report, below, like any other. Either ctx was canceled and the task hung on shutdown, or
		// nothing has told the task to stop yet and a runner nested inside it gave up on a hung task of its own. The runner wraps the
		// task's error, so that inner ErrTaskDidNotStop reaches here too, and only taskCtx tells the two apart.
		t.logger.Error("grace period expired before task stopped", "error", err)
		return ErrGracePeriodExpired
	}

	// Report task status
	if err == nil {
		t.logger.Info("task terminated without error")
	} else {
		t.logger.Error("task terminated with error", "error", err)
	}

	// Wait for the min duration. This has already elapsed if the task ran to its timeout or ctx was canceled.
	t.logger.Info("waiting for task duration to finish")
	<-taskCtx.Done()
	t.logger.Info("task complete", "error", err)

	return err
}

func (t *Timed) Cleanup(ctx context.Context) error {
	// Intentional no-op. Wrapped task is run inside of runner, which will handle cleanup
	return nil
}
