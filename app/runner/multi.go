package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tessellated-io/fractal/core/log"
)

// MultiRunner runs several runners concurrently and asks all of them to stop as soon as the first one finishes. Run returns nil when
// every runner returned nil. Otherwise it returns one error that wraps every failed runner's error, each named by its task, so
// errors.Is and errors.As see through it to a task's sentinel or to ErrTaskDidNotStop.
type MultiRunner struct {
	name    string
	runners []Runner

	logger *log.Logger
}

var _ Runner = (*MultiRunner)(nil)

type runnerResult struct {
	// task name
	taskName string

	// result of running and cleaning up, or nil
	err error
}

func NewMultiRunner(name string, runners []Runner, logger *log.Logger) *MultiRunner {
	return &MultiRunner{
		name:    name,
		runners: runners,
		logger:  logger.With("module", "multirunner"),
	}
}

func (m *MultiRunner) Name() string {
	return m.name
}

func (m *MultiRunner) Run(ctx context.Context) error {
	logger := m.logger

	// Fork context to have a cancellation fn
	runnerCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Create a channel for `n` workers
	resultsCh := make(chan *runnerResult, len(m.runners))

	// Run each worker
	for _, runner := range m.runners {
		go runRunner(runnerCtx, runner, resultsCh)
	}

	// Read back results from `n` runners
	// Runners will handle listening for errors, parent context cancellation, signals so no need to try to do this ourselves
	var taskErrs []error
	for i := 0; i < len(m.runners); i++ {
		logger := m.logger.With("completed", i)

		// Get the next error
		logger.Debug("waiting for a result from task")
		result := <-resultsCh
		logger = logger.With("task", result.taskName)

		// If this is the first result, cancel the context to shut down other runners
		if i == 0 {
			cancel()
		}

		// If error is nil, log and continue
		if result.err == nil {
			logger.Info("task terminated cleanly")
		} else {
			// Otherwise log it and keep it for the caller
			logger.Error("task finished with error", "error", result.err)
			taskErrs = append(taskErrs, nameTaskError(result.taskName, result.err))
		}
	}

	// Determine whether to return an err
	if len(taskErrs) == 0 {
		logger.Info("all tasks terminated cleanly")
		return nil
	}

	// Wrap every failure, so errors.Is and errors.As see through the combined error to each task's own
	logger.Error("some tasks failed to terminate cleanly", "failed", len(taskErrs))
	return fmt.Errorf("%d tasks failed to terminate cleanly, see logs: %w", len(taskErrs), errors.Join(taskErrs...))
}

// Makes sure a failed runner's error says which task failed. The runner built by NewRunner already names its task in its error; a
// Runner implementation that does not is prefixed with its name here.
func nameTaskError(taskName string, err error) error {
	if strings.Contains(err.Error(), taskName) {
		return err
	}

	return fmt.Errorf("task %s: %w", taskName, err)
}

func runRunner(ctx context.Context, runner Runner, resultCh chan<- *runnerResult) {
	err := runner.Run(ctx)

	// Bundle a runner result
	result := &runnerResult{
		taskName: runner.Name(),
		err:      err,
	}

	// Plumb back result
	resultCh <- result
}
