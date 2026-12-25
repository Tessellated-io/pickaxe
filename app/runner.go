package app

import (
	"context"
	"fmt"
	"sync"
)

// runnable is a component that a runner manages. In practice, this is always a Task or a Resource.
type runnable interface {
	Name() string
}

// runner is a wrapper around a runnable that manages lifecycle and discovers what methods are callable.
//
// Commands on runners only return errors if the lifecycle state itself is mismanaged. Under correct call ordering, no calls to runner
// should return an error.
//
// Each api method on a runner will return a channel that will read the error back from the lifecycle. In the case that a lifecycle hook is
// not implemented, `nil` is immediately sent to the channel.
//
// Start and Stop execute asynchronously. Although callers must invoke Start before Stop, the underlying component's Stop method may execute
// before, during, or after its Start method.
//
// Cleanup is permitted before startup or after both Start and Stop have completed. It never executes concurrently with either method.
type runner struct {
	component runnable

	// mu protects all fields below
	mu *sync.Mutex

	// cancelRunCtx is the context cancellation function for the context that was forked to start the component
	cancelRunCtx context.CancelFunc

	// lifecycleState is the current state machine state the runner is in
	lifecycleState runnerState

	// remainingStepsBeforeStopped is how many steps remain until the runner is stopped. This is because a component with a start() and stop()
	// that do asynchronous work could terminate in any order.
	remainingStepsBeforeStopped uint8
}

func newRunner(component runnable) *runner {
	r := &runner{
		component:      component,
		mu:             &sync.Mutex{},
		cancelRunCtx:   nil,
		lifecycleState: runnerStateReady,

		// Always set to 2. There are a number of edge cases around call ordering and missing methods. To simplify, we always decrement the
		// counter in Start()/Stop(): synchronously if the component has no async work to perform, or at the completion of async work if it does
		remainingStepsBeforeStopped: 2,
	}
	return r
}

// Runner passes through the component's name without modification
func (r *runner) Name() string {
	// Pass through the component's name
	return r.component.Name()
}

func (r *runner) Start(ctx context.Context) (<-chan error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Runner has to be in the ready state.
	if r.lifecycleState != runnerStateReady {
		return nil, fmt.Errorf("cannot start %s, invalid lifecycle state %s", r.Name(), r.lifecycleState)
	}

	// Update state to be running
	r.lifecycleState = runnerStateRunning

	// Create an async channel to send the error to the client
	runCh := make(chan error, 1)

	// Check if component can run
	task, ok := r.component.(Task)
	if !ok {
		// If component cannot run, then there is nothing to do. Decrement the remainingStepsBeforeStopped, and send nil as the result to the
		// channel
		r.setPhaseCompleteForStopLocked()

		runCh <- nil
		close(runCh)

		return runCh, nil
	}

	// Fork the context and capture the cancellation fn
	runCtx, cancel := context.WithCancel(ctx)
	r.cancelRunCtx = cancel

	// Start the task in the background
	go func() {
		defer r.cancelRunCtx()

		err := task.Start(runCtx)

		// Decrement the remainingStepsBeforeStopped now that start has finished
		r.setPhaseCompleteForStop()

		// Send result to the client
		runCh <- err
		close(runCh)
	}()

	return runCh, nil
}

func (r *runner) Stop(ctx context.Context) (<-chan error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Runner must be running to have stop called.
	if r.lifecycleState != runnerStateRunning {
		return nil, fmt.Errorf("cannot initiate stop for %s, invalid lifecycle state %s", r.Name(), r.lifecycleState)
	}

	// Set our state to stop requested
	r.lifecycleState = runnerStateStopRequested

	// Create an async channel to send the error to the client
	stopCh := make(chan error, 1)

	// Check if anything is started. This covers the case where the wrapped component isn't a task. The initial check in this method that the
	// lifecycle state was running guarantees that Start() has been called and the runner had a chance to populate this field
	if r.cancelRunCtx == nil {
		// If component cannot run, then there is nothing to do. Decrement the remainingStepsBeforeStopped, and send nil as the result to the
		// channel
		r.setPhaseCompleteForStopLocked()

		stopCh <- nil
		close(stopCh)
		return stopCh, nil
	}

	// Cancel the run context so that Start() should stop running
	r.cancelRunCtx()

	// Check if the component has a Stop fn
	stoppable, ok := r.component.(StoppableTask)
	if !ok {
		// If no stop function, there is nothing else to do.  Decrement the remainingStepsBeforeStopped, and send nil as the result to the
		// channel
		r.setPhaseCompleteForStopLocked()

		// Nothing to do
		stopCh <- nil
		close(stopCh)
		return stopCh, nil
	}

	// Request a stop, and keep track of the error
	go func() {
		stopErr := stoppable.Stop(ctx)

		// Decrement the remainingStepsBeforeStopped now that stop has finished
		r.setPhaseCompleteForStop()

		// Send result to the client
		stopCh <- stopErr
		close(stopCh)
	}()

	return stopCh, nil
}

func (r *runner) Cleanup(ctx context.Context) (<-chan error, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Can only clean up tasks that have not been started, or which have fully stopped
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

func (r *runner) setPhaseCompleteForStop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.setPhaseCompleteForStopLocked()
}

// Caller must hold r.mu.
func (r *runner) setPhaseCompleteForStopLocked() {
	r.remainingStepsBeforeStopped--
	if r.remainingStepsBeforeStopped == 0 {
		r.lifecycleState = runnerStateStopped
	}
}
