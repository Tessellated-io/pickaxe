package task_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/tessellated-io/fractal/core/runner/task"
	"github.com/tessellated-io/fractal/core/traceid"
)

// Records the pings a polling task sends, and signals each one so tests can wait for it. Can be told to fail upserts, or to hold every
// ping open until its context is canceled, the way a real request to an unreachable server would until the context ends it.
type fakeHealthClient struct {
	mu        sync.Mutex
	upserts   int
	successes int
	failures  int

	upsertErr              error
	holdPingsUntilCanceled bool

	pinged chan struct{}
}

func newFakeHealthClient() *fakeHealthClient {
	return &fakeHealthClient{
		pinged: make(chan struct{}, 1),
	}
}

func (f *fakeHealthClient) UpsertCheck(ctx context.Context, slug string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.upserts++
	return f.upsertErr
}

func (f *fakeHealthClient) SendSuccess(ctx context.Context, slug string) error {
	f.mu.Lock()
	f.successes++
	f.mu.Unlock()

	f.signalPing()
	return f.finishPing(ctx)
}

func (f *fakeHealthClient) SendFailure(ctx context.Context, slug string) error {
	f.mu.Lock()
	f.failures++
	f.mu.Unlock()

	f.signalPing()
	return f.finishPing(ctx)
}

// Completes a ping, or holds it open until the context ends if configured to
func (f *fakeHealthClient) finishPing(ctx context.Context) error {
	if !f.holdPingsUntilCanceled {
		return nil
	}

	<-ctx.Done()
	return ctx.Err()
}

// Signals a ping without blocking the task if nobody is waiting
func (f *fakeHealthClient) signalPing() {
	select {
	case f.pinged <- struct{}{}:
	default:
	}
}

func (f *fakeHealthClient) counts() (upserts, successes, failures int) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.upserts, f.successes, f.failures
}

// Runs the polling task's Start on a cancelable context. Returns a fn that cancels the context and a channel that receives Start's result.
func startPolling(tb testing.TB, polling *task.PollingRunnable) (context.CancelFunc, <-chan error) {
	tb.Helper()

	ctx, cancel := context.WithCancel(tb.Context())
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- polling.Start(ctx)
	}()

	return cancel, resultCh
}

// The check must be registered before polling begins. If that fails, Start fails and nothing is polled or reported.
func TestPolling_FailsToStartIfUpsertFails(t *testing.T) {
	polled := make(chan struct{}, 1)
	pollFn := func(ctx context.Context, traceId traceid.TraceId) error {
		select {
		case polled <- struct{}{}:
		default:
		}
		return nil
	}

	upsertErr := errors.New("healthchecks.io unreachable")
	health := newFakeHealthClient()
	health.upsertErr = upsertErr
	polling := task.NewPollingWithHealthClient("unit-test", pollFn, time.Hour, health, "unit-test", 0, logger)

	err := polling.Start(t.Context())
	assert.ErrorIs(t, err, upsertErr)

	select {
	case <-polled:
		t.Fatal("polled despite a failed upsert")
	default:
	}
	_, successes, failures := health.counts()
	assert.Equal(t, 0, successes)
	assert.Equal(t, 0, failures)
}

// A report to healthchecks that is in flight when shutdown arrives is abandoned, so Start returns promptly instead of waiting on the network
func TestPolling_ShutdownAbandonsReportInFlight(t *testing.T) {
	pollFn := func(ctx context.Context, traceId traceid.TraceId) error {
		return nil
	}

	// Pings hang until their context is canceled, like a request to a server that never answers
	health := newFakeHealthClient()
	health.holdPingsUntilCanceled = true
	polling := task.NewPollingWithHealthClient("unit-test", pollFn, time.Hour, health, "unit-test", 0, logger)

	cancel, resultCh := startPolling(t, polling)
	waitFor(t, health.pinged, "report to start")

	// Shut down while the report is hanging
	shutdownStart := time.Now()
	cancel()
	assert.ErrorIs(t, waitFor(t, resultCh, "Start to return"), context.Canceled)
	assert.Less(t, time.Since(shutdownStart), time.Second, "shutdown waited on the health report")
}

// A poll that is cut short by shutdown is not a failure. Nothing is reported to healthchecks, and Start returns the context error.
func TestPolling_ShutdownDuringPollIsNotAFailure(t *testing.T) {
	// Poll blocks until its context is canceled
	pollStarted := make(chan struct{}, 1)
	pollFn := func(ctx context.Context, traceId traceid.TraceId) error {
		select {
		case pollStarted <- struct{}{}:
		default:
		}

		<-ctx.Done()
		return ctx.Err()
	}

	// No failures are allowed, so a poll counted as a failure would be reported immediately
	health := newFakeHealthClient()
	polling := task.NewPollingWithHealthClient("unit-test", pollFn, time.Hour, health, "unit-test", 0, logger)

	cancel, resultCh := startPolling(t, polling)
	waitFor(t, pollStarted, "poll to start")

	// Shut down mid-poll
	cancel()
	assert.ErrorIs(t, waitFor(t, resultCh, "Start to return"), context.Canceled)

	// Nothing should have been reported
	_, successes, failures := health.counts()
	assert.Equal(t, 0, failures, "shutdown was reported as a failure")
	assert.Equal(t, 0, successes)
}

// A poll that fails while the task is running is reported as a failure once the allowance is exhausted
func TestPolling_FailureIsReportedWhileRunning(t *testing.T) {
	pollErr := errors.New("unit test poll failure")
	pollFn := func(ctx context.Context, traceId traceid.TraceId) error {
		return pollErr
	}

	health := newFakeHealthClient()
	polling := task.NewPollingWithHealthClient("unit-test", pollFn, time.Hour, health, "unit-test", 0, logger)

	cancel, resultCh := startPolling(t, polling)
	waitFor(t, health.pinged, "failure to be reported")

	cancel()
	assert.ErrorIs(t, waitFor(t, resultCh, "Start to return"), context.Canceled)

	_, successes, failures := health.counts()
	assert.Equal(t, 1, failures)
	assert.Equal(t, 0, successes)
}

// A context error that the poll produces on its own, while the task's context is still live, is a real failure
func TestPolling_ContextErrorInsidePollIsAFailure(t *testing.T) {
	// Poll fails on a context of its own, the way a timed out request inside it would
	pollFn := func(ctx context.Context, traceId traceid.TraceId) error {
		sub, cancel := context.WithCancel(ctx)
		cancel()
		return sub.Err()
	}

	health := newFakeHealthClient()
	polling := task.NewPollingWithHealthClient("unit-test", pollFn, time.Hour, health, "unit-test", 0, logger)

	cancel, resultCh := startPolling(t, polling)
	waitFor(t, health.pinged, "failure to be reported")

	cancel()
	assert.ErrorIs(t, waitFor(t, resultCh, "Start to return"), context.Canceled)

	_, successes, failures := health.counts()
	assert.Equal(t, 1, failures)
	assert.Equal(t, 0, successes)
}

// A successful poll is reported as a success, after the check has been upserted on start
func TestPolling_SuccessIsReported(t *testing.T) {
	pollFn := func(ctx context.Context, traceId traceid.TraceId) error {
		return nil
	}

	health := newFakeHealthClient()
	polling := task.NewPollingWithHealthClient("unit-test", pollFn, time.Hour, health, "unit-test", 0, logger)

	cancel, resultCh := startPolling(t, polling)
	waitFor(t, health.pinged, "success to be reported")

	cancel()
	assert.ErrorIs(t, waitFor(t, resultCh, "Start to return"), context.Canceled)

	upserts, successes, failures := health.counts()
	assert.Equal(t, 1, upserts)
	assert.Equal(t, 1, successes)
	assert.Equal(t, 0, failures)
}
