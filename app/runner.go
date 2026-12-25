package app

import (
	"context"
	"fmt"
	"sync"
)

// Runner lifecycle state
type runnerState uint8

const (
	runnerStateReady runnerState = iota
	runnerStateRunning
	runnerStateStopRequested // stop has been called
	runnerStateStopping      // stop has been called, and the internal stop call has been completed
	runnerStateStopped       // stop has been called, and the internal stop call has been completed, and the task has finished
	runnerStateCleaningUp
	runnerStateCleanedUp
)

var runnerStateToText = map[runnerState]string{
	runnerStateReady:         "runner_state_ready",
	runnerStateRunning:       "runner_state_running",
	runnerStateStopRequested: "runner_state_stop_requested",
	runnerStateStopping:      "runner_state_stopping",
	runnerStateStopped:       "runner_state_stopped",
	runnerStateCleaningUp:    "runner_state_cleaning_up",
	runnerStateCleanedUp:     "runnerStateCleanedUp",
}

// fmt.Stringer

func (r runnerState) String() string {
	str, ok := runnerStateToText[r]
	if ok {
		return str
	}
	return fmt.Sprintf("unknown runner state: %d", r)
}

// runnable is a component that a runner manages. In practice, this is always a Task or a Resource
type runnable interface {
	Name() string
}

// runner is a wrapper around a runnable that managers lifecycle and discovers what methods are callable.
// commands on runners only return errors if the lifecycle state itself is mismanaged. Under correct call ordering, no calls to runner
// should return an error. Clients should call getErrors() at the end of a lifecycle to inspect the errors.
type runner struct {
	component runnable

	mu                   *sync.Mutex
	cancelRunCtx         context.CancelFunc
	lifecycleState       runnerState
	remainingForFullStop uint8
}

func newRunner(component runnable) *runner {
	var remainingForFullStop uint8 = 0
	_, ok := component.(Task)
	if ok {
		remainingForFullStop++
	}
	_, ok = component.(StoppableTask)
	if ok {
		remainingForFullStop++
	}

	r := &runner{
		component:            component,
		mu:                   &sync.Mutex{},
		cancelRunCtx:         nil,
		lifecycleState:       runnerStateReady,
		remainingForFullStop: remainingForFullStop,
	}
	return r
}

// CleanableTask / StoppableTask

func (r *runner) Name() string {
	// Pass through the component's name
	return r.component.Name()
}

// Asynchronously start the task. Completion is sent via the returned channel. For wrapped tasks that do not run, this channel will be
// closed immediately.
func (r *runner) Start(ctx context.Context) (<-chan error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// If runner is stopped, return an error
	if r.lifecycleState > runnerStateReady {
		return nil, fmt.Errorf("cannot start %s, invalid lifecycle state %s", r.Name(), r.lifecycleState)
	}

	// Update state to be running
	r.lifecycleState = runnerStateRunning

	// Create an async channel to signal done
	runDoneCh := make(chan error, 1)

	// Check if the component can run
	task, ok := r.component.(Task)
	if !ok {
		// If not runnable, nothing to do, send to channel immediately
		runDoneCh <- nil
		close(runDoneCh)
		return runDoneCh, nil
	}

	// Fork the context and capture the cancellation fn
	runCtx, cancel := context.WithCancel(ctx)
	r.cancelRunCtx = cancel

	// Start the task in the background, plumbing the error to the shared error collator
	go func() {
		defer r.cancelRunCtx()

		err := task.Start(runCtx)

		// Acquire mutex, update lifecycle state, set the run err and close the channel
		r.setRunComponentDone()
		runDoneCh <- err
		close(runDoneCh)
	}()

	return runDoneCh, nil
}

func (r *runner) Stop(ctx context.Context) (<-chan error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check that we are not already stopped
	if r.lifecycleState != runnerStateRunning {
		return nil, fmt.Errorf("cannot initiate stop for %s, invalid lifecycle state %s", r.Name(), r.lifecycleState)
	}

	// Set our state to stop requested, and defer a call to set the state to stopping
	r.lifecycleState = runnerStateStopRequested

	// Create a channel to signal stop is complete
	stopDoneCh := make(chan error, 1)

	// Check if anything is started. This covers the case where stopped is called before start, and the case where the wrapped component isn't
	// a task
	if r.cancelRunCtx == nil {
		// Set as stopped to advance lifecycle state
		r.lifecycleState = runnerStateStopped

		stopDoneCh <- nil
		close(stopDoneCh)
		return stopDoneCh, nil
	}

	// Cancel the run context
	r.cancelRunCtx()

	// Check if the component has a Stop fn
	stoppable, ok := r.component.(StoppableTask)
	if !ok {
		// Nothing to do
		close(stopDoneCh)
		return stopDoneCh, nil
	}

	// Request a stop, and keep track of the error
	go func() {
		stopErr := stoppable.Stop(ctx)

		// Acquire mutex, update lifecycle state, set the run err and close the channel
		r.setRunComponentDone()
		stopDoneCh <- stopErr
		close(stopDoneCh)
	}()

	return stopDoneCh, nil
}

func (r *runner) Cleanup(ctx context.Context) (<-chan error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Cannot only clean up tasks that have not been started, or which have fully stopped
	if !(r.lifecycleState == runnerStateReady || r.lifecycleState == runnerStateStopped) {
		return nil, fmt.Errorf("unable to initiate cleanup for %s, invalid lifecycle state %s", r.Name(), r.lifecycleState)
	}

	// Make a channel for the result
	cleanupDoneCh := make(chan error, 1)

	// Set state to cleaning up and defer a call to set the task as cleaned up
	r.lifecycleState = runnerStateCleaningUp

	// Check if wrapped component implements the Cleanable interface
	cleanable, ok := r.component.(Cleanable)
	if !ok {
		// Advance lifecycle state
		r.lifecycleState = runnerStateCleanedUp

		// If it doesn't support the Cleanable interface, there is nothing to do
		cleanupDoneCh <- nil
		close(cleanupDoneCh)
		return cleanupDoneCh, nil
	}

	// Request a cleanup and keep track of the error
	go func() {
		cleanupErr := cleanable.Cleanup(ctx)

		// Acquire mutex, update lifecycle state, set the run err and close the channel
		r.mu.Lock()
		defer r.mu.Unlock()
		r.lifecycleState = runnerStateCleanedUp
		cleanupDoneCh <- cleanupErr
		close(cleanupDoneCh)
	}()

	return cleanupDoneCh, nil
}

// Helpers

func (r *runner) setRunComponentDone() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.remainingForFullStop--
	if r.remainingForFullStop == 0 {
		r.lifecycleState = runnerStateStopped
	}
}
