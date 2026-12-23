package runner_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/fractal/core/runner"
)

func TestMultiRunner_RunsMultiple(t *testing.T) {
	ctx := t.Context()

	// Make several successful runners
	const runnerCount = 4
	runners := makeSuccessfulRunners(t, runnerCount)

	// Create a multirunner
	multiRunner := runner.NewMultiRunner("unit-test", runners, logger)

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the multirunner
	err := multiRunner.Run(ctx)

	// Assert there should not be an error
	assert.Nil(t, err)

	// Assert that run and cleanup counts incremented
	assert.Equal(t, initialRunCount+runnerCount, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+runnerCount, cleanupCallCount.Load())
}

func TestMultiRunner_RunsMultiple_SingleFailure(t *testing.T) {
	ctx := t.Context()

	// Make several successful runners
	const runnerCount = 4
	runners := makeSuccessfulRunners(t, runnerCount)

	// And a failing runner
	r, err := runner.NewRunner("unit-test-failing", failingRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)
	runners = append(runners, r)

	// Create a multirunner
	multiRunner := runner.NewMultiRunner("unit-test", runners, logger)

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the multirunner
	err = multiRunner.Run(ctx)

	// Assert there should be an error, and that it wraps the task's
	assert.NotNil(t, err)
	assert.ErrorIs(t, err, errFailingRun)

	// Assert that run and cleanup counts incremented
	assert.Equal(t, initialRunCount+runnerCount+1, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+runnerCount+1, cleanupCallCount.Load())
}

func TestMultiRunner_RunsMultiple_MultipleFailure(t *testing.T) {
	ctx := t.Context()

	// Make several successful runners
	const runnerCount = 4
	runners := makeSuccessfulRunners(t, runnerCount)

	// And a few failing runners
	f1, err := runner.NewRunner("unit-test-failing-1", failingRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)
	runners = append(
		runners,
		f1,
	)
	f2, err := runner.NewRunner("unit-test-failing-2", failingRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)
	runners = append(
		runners,
		f2,
	)
	f3, err := runner.NewRunner("unit-test-failing-3", failingRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)
	runners = append(
		runners,
		f3,
	)

	// Create a multirunner
	multiRunner := runner.NewMultiRunner("unit-test", runners, logger)

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the multirunner
	err = multiRunner.Run(ctx)

	// Assert there should be an error, that it wraps the tasks' and counts every failure
	assert.NotNil(t, err)
	assert.ErrorIs(t, err, errFailingRun)
	assert.ErrorContains(t, err, "3 tasks failed to terminate cleanly")

	// Assert that run and cleanup counts incremented
	assert.Equal(t, initialRunCount+runnerCount+3, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+runnerCount+3, cleanupCallCount.Load())
}

func TestMultiRunner_RunsMultiple_CancelsForContext(t *testing.T) {
	ctx := t.Context()

	// Make several successful runners
	const runnerCount = 4
	runners := makeSuccessfulRunners(t, runnerCount)

	// Create a multirunner
	multiRunner := runner.NewMultiRunner("unit-test", runners, logger)

	// Fork context to have a cancel
	runnerCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the multirunner
	wg := &sync.WaitGroup{}
	wg.Add(1)
	go func() {
		_ = multiRunner.Run(runnerCtx)
		wg.Done()
	}()

	// Cancel context after 2s
	go func() {
		time.Sleep(cancelTimeout)
		cancel()
	}()

	// Wait for the runner to complete
	wg.Wait()

	// Assert that run and cleanup counts incremented
	assert.Equal(t, initialRunCount+runnerCount, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+runnerCount, cleanupCallCount.Load())
}

// Shutdown on a signal is covered by TestMultiRunner_ShutsDownOnSignal in signals_test.go, which drives the shared signal listener
// through a fake rather than sending a signal to the test process.

func TestMultiRunner_RunsMultiple_CancelsForRunComplete(t *testing.T) {
	ctx := t.Context()

	// Make several successful runners
	const runnerCount = 4
	runners := makeSuccessfulRunners(t, runnerCount)

	// Create a multirunner
	multiRunner := runner.NewMultiRunner("unit-test", runners, logger)

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the multirunner
	var err error
	wg := &sync.WaitGroup{}
	wg.Add(1)
	go func() {
		err = multiRunner.Run(ctx)
		wg.Done()
	}()

	// Wait for the runner to complete
	wg.Wait()

	// Should not have an error
	assert.Nil(t, err)

	// Assert that run and cleanup counts incremented
	assert.Equal(t, initialRunCount+runnerCount, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+runnerCount, cleanupCallCount.Load())
}

func TestMultiRunner_RunsMultiple_CancelsForRunError(t *testing.T) {
	ctx := t.Context()

	// Make several successful runners
	const runnerCount = 4
	runners := makeIndefiniteRunners(t, runnerCount)

	// And a failing runner
	r, err := runner.NewRunner("unit-test-failing", failingRunFn, successfulCleanupFn, cleanupTimeout, logger)
	assert.NoError(t, err)
	runners = append(runners, r)

	// Create a multirunner
	multiRunner := runner.NewMultiRunner("unit-test", runners, logger)

	// Capture current values of run/cleanup
	initialRunCount := runCallCount.Load()
	initialCleanupCount := cleanupCallCount.Load()

	// Run the multirunner
	wg := &sync.WaitGroup{}
	wg.Add(1)
	go func() {
		err = multiRunner.Run(ctx)
		wg.Done()
	}()

	// Wait for the runner to complete
	wg.Wait()

	// Should have an error that wraps the task's
	assert.NotNil(t, err)
	assert.ErrorIs(t, err, errFailingRun)

	// Assert that run and cleanup counts incremented
	assert.Equal(t, initialRunCount+runnerCount+1, runCallCount.Load())
	assert.Equal(t, initialCleanupCount+runnerCount+1, cleanupCallCount.Load())
}

// The error from a MultiRunner wraps every failed child's error, so errors.Is sees through it to a task's own sentinel and to the
// runner's ErrTaskDidNotStop alike, and the message says which tasks failed
func TestMultiRunner_ErrorWrapsEveryChildError(t *testing.T) {
	// A task that ignores cancellation and only exits when the test releases it, so its runner abandons it at the cleanup timeout
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	hungRunFn := func(ctx context.Context) error {
		<-release
		return nil
	}
	hung, err := runner.NewRunner("unit-test-hung", hungRunFn, noopCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	// A task that fails with a sentinel. It finishes first, which makes the multirunner cancel the hung task.
	failing, err := runner.NewRunner("unit-test-failing", failingRunFn, noopCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	multiRunner := runner.NewMultiRunner("unit-test", []runner.Runner{hung, failing}, logger)
	err = multiRunner.Run(t.Context())

	assert.ErrorIs(t, err, errFailingRun)
	assert.ErrorIs(t, err, runner.ErrTaskDidNotStop)
	assert.ErrorContains(t, err, "2 tasks failed to terminate cleanly")
	assert.ErrorContains(t, err, "unit-test-hung")
	assert.ErrorContains(t, err, "unit-test-failing")
}

// A Runner whose error does not say which task failed is named in the combined error. One that already names its task, like the
// runner built by NewRunner, is not named twice.
func TestMultiRunner_ErrorNamesEachFailedRunner(t *testing.T) {
	bare := &bareErrorRunner{name: "unit-test-bare", err: errBareRun}
	named, err := runner.NewRunner("unit-test-failing", failingRunFn, noopCleanupFn, cleanupTimeout, logger)
	require.NoError(t, err)

	multiRunner := runner.NewMultiRunner("unit-test", []runner.Runner{bare, named}, logger)
	err = multiRunner.Run(t.Context())

	assert.ErrorIs(t, err, errBareRun)
	assert.ErrorIs(t, err, errFailingRun)
	assert.Equal(t, 1, strings.Count(err.Error(), "unit-test-bare"))
	assert.Equal(t, 1, strings.Count(err.Error(), "unit-test-failing"))
}

var errBareRun = errors.New("simulated failure in a bare runner")

// A Runner that returns its error as is, without naming its task
type bareErrorRunner struct {
	name string
	err  error
}

func (r *bareErrorRunner) Name() string {
	return r.name
}

func (r *bareErrorRunner) Run(ctx context.Context) error {
	return r.err
}

func makeSuccessfulRunners(tb testing.TB, count int) []runner.Runner {
	tb.Helper()

	runners := []runner.Runner{}
	for i := 0; i < count; i++ {
		runner, err := runner.NewRunner(fmt.Sprintf("unit-test-successful-%d", i), successfulRunFn, successfulCleanupFn, cleanupTimeout, logger)
		assert.NoError(tb, err)
		runners = append(runners, runner)
	}

	return runners
}

func makeIndefiniteRunners(tb testing.TB, count int) []runner.Runner {
	tb.Helper()

	runners := []runner.Runner{}
	for i := 0; i < count; i++ {
		runner, err := runner.NewRunner(fmt.Sprintf("unit-test-indefinite-%d", i), indefiniteRunFn, successfulCleanupFn, cleanupTimeout, logger)
		assert.NoError(tb, err)

		runners = append(runners, runner)
	}

	return runners
}
