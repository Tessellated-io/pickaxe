package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/tessellated-io/pickaxe/log"
	"github.com/tessellated-io/pickaxe/slicesx"
)

// Watchdog that enforces only one application can be made
var watchdog atomic.Bool

type app struct {
	mu        *sync.Mutex
	tasks     []Task
	resources []Resource

	started bool

	logger *log.Logger
}

var _ App = (*app)(nil)

func NewApp(logger *log.Logger) (App, error) {
	if watchdog.Swap(true) {
		return nil, errors.New("cannot initialize multiple apps")
	}

	a := &app{
		mu:        &sync.Mutex{},
		tasks:     []Task{},
		resources: []Resource{},

		started: false,

		logger: logger.With("module", "app"),
	}
	return a, nil
}

// App

func (a *app) AddResource(r Resource) error {
	if r == nil {
		return errors.New("cannot add nil resource to app")
	}
	if _, ok := r.(Task); ok {
		return fmt.Errorf("cannot register task %s as a resource", r.Name())
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.started {
		return fmt.Errorf("cannot add resource %s to running app", r.Name())
	}

	a.warnForDuplicateNames(r.Name())

	a.resources = append(a.resources, r)
	return nil
}

func (a *app) AddTask(t Task) error {
	if t == nil {
		return errors.New("cannot add nil task to app")
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.started {
		return fmt.Errorf("cannot add task %s to running app", t.Name())
	}

	a.warnForDuplicateNames(t.Name())

	a.tasks = append(a.tasks, t)
	return nil
}

func (a *app) Run(ctx context.Context) error {
	// Set app as started. This prevents any other tasks/resources from being added to the app, making them immutable.
	err := a.setRunning()
	if err != nil {
		return err
	}

	// Wrap tasks into runners
	taskRunners := slicesx.Map(a.tasks, func(t Task) *runner { return newRunner(t) })
	resourceRunners := slicesx.Map(a.resources, func(r Resource) *runner { return newRunner(r) })

	// Derive a shared context for all runners
	// TODO: implement catching/handling of signals
	sharedCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Start every task runner. This should be a no-op, but is required to advance the runner lifecycle
	for _, r := range resourceRunners {
		resultCh, err := r.Start(sharedCtx)
		if err != nil {
			return fmt.Errorf("unable to call start on resource %s: %w", r.Name(), err)
		}

		// resultCh should be populated synchronously for a resource
		select {
		case err := <-resultCh:
			if err != nil {
				return fmt.Errorf("resource %s started with error: %w", r.Name(), err)
			}
		default:
			return fmt.Errorf("resource %s did not start synchronously: %w", r.Name(), err)
		}
	}

	// Runner result is the result of a runner
	type runnerResult struct {
		runner *runner
		err    error
	}

	// Create a channel that will hold the results of tasks
	taskResultsCh := make(chan *runnerResult, len(taskRunners))
	for _, r := range taskRunners {
		runCh, err := r.Start(sharedCtx)
		if err != nil {
			return fmt.Errorf("unable to call start on task %s: %w", r.Name(), err)
		}

		go func() {
			taskResultsCh <- &runnerResult{
				runner: r,
				err:    <-runCh,
			}
		}()
	}

	// Create an array to hold the results of run
	taskRunResults := []*runnerResult{}

	// Wait for the first runner to terminate, or the parent context to shutdown (via signal catching or otherwise)
	select {
	case <-ctx.Done():
		a.logger.Info("app received shutdown signal from context")
	case taskResult := <-taskResultsCh:
		a.logger.Info("task finished, starting shutdown", "task", taskResult.runner.Name(), "result", taskResult.err)
		taskRunResults = append(taskRunResults, taskResult)
	}

	// TODO: Call `stop` on all runners and wait for all runners to stop
	// TODO: Collate run results on all task runners
	// TODO: call cleanup on all task runners
	// TODO: call cleanup on all resource runners

	panic("unimplemented")
}

func (a *app) Cleanup(ctx context.Context) error {
	panic("unimplemented")
}

// Helpers

func (a *app) setRunning() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.started {
		return errors.New("cannot call run multiple times on an app")
	}

	a.started = true
	return nil
}

func (a *app) warnForDuplicateNames(name string) {
	found := false
	for _, t := range a.tasks {
		if t.Name() == name {
			found = true
		}
	}
	for _, r := range a.resources {
		if r.Name() == name {
			found = true
		}
	}

	if found {
		a.logger.Warn(
			"multiple components registered with the same name",
			"name", name,
		)
	}
}
