package runner

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/fractal/core/log"
)

// NOTE: These tests swap the package-level notifySignals/stopSignals hooks and some drive the shared root through Run. That is safe only
// because nothing in this package uses t.Parallel.

// Stands in for os/signal. It records registrations, delivers signals with os/signal's non-blocking semantics, checks that Stop is
// called with the channel that was registered, and can hold the first Stop open so a test can observe ordering around it.
type fakeSignals struct {
	mu              sync.Mutex
	notifyCalls     int
	stopCalls       int
	mismatchedStops int
	channel         chan<- os.Signal

	// When set, the next Stop sends on stopEntered and then blocks until stopProceed is closed. Cleared once used.
	stopEntered chan struct{}
	stopProceed chan struct{}
}

func installFakeSignals(tb testing.TB) *fakeSignals {
	tb.Helper()

	fake := &fakeSignals{}
	realNotify, realStop := notifySignals, stopSignals

	notifySignals = func(c chan<- os.Signal, sig ...os.Signal) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.notifyCalls++
		fake.channel = c
	}
	stopSignals = func(c chan<- os.Signal) {
		fake.mu.Lock()
		fake.stopCalls++
		if fake.channel != nil && c != fake.channel {
			fake.mismatchedStops++
		}
		fake.channel = nil
		entered, proceed := fake.stopEntered, fake.stopProceed
		fake.stopEntered, fake.stopProceed = nil, nil
		fake.mu.Unlock()

		if entered != nil {
			entered <- struct{}{}
			<-proceed
		}
	}
	tb.Cleanup(func() {
		notifySignals = realNotify
		stopSignals = realStop
	})

	return fake
}

func (f *fakeSignals) counts() (notifies, stops, mismatchedStops int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.notifyCalls, f.stopCalls, f.mismatchedStops
}

// Makes the next Stop announce itself and wait for the test's go-ahead
func (f *fakeSignals) holdNextStop() (entered <-chan struct{}, proceed chan<- struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopEntered = make(chan struct{}, 1)
	f.stopProceed = make(chan struct{})
	return f.stopEntered, f.stopProceed
}

// Delivers a signal to the registered channel the way os/signal does: without blocking, so a listener that would drop it fails the test
func (f *fakeSignals) send(tb testing.TB, sig os.Signal) {
	tb.Helper()

	f.mu.Lock()
	channel := f.channel
	f.mu.Unlock()
	require.NotNil(tb, channel, "no listener registered")

	select {
	case channel <- sig:
	default:
		tb.Fatalf("listener channel would drop the signal")
	}
}

// Waits for a context to be done, failing the test if it is not within a bound
func requireDone(tb testing.TB, ctx context.Context) {
	tb.Helper()

	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		tb.Fatal("context was not canceled")
	}
}

// Fails the test if the context becomes done within the wait
func requireNotDoneFor(tb testing.TB, ctx context.Context, wait time.Duration) {
	tb.Helper()

	select {
	case <-ctx.Done():
		tb.Fatalf("context was canceled: %v", context.Cause(ctx))
	case <-time.After(wait):
	}
}

// Receives from a channel, failing the test if nothing arrives within a bound
func receiveWithin[T any](tb testing.TB, ch <-chan T, what string) T {
	tb.Helper()

	select {
	case value := <-ch:
		return value
	case <-time.After(5 * time.Second):
		tb.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

// One listener is registered for the process no matter how many runners derive from the root, it is unregistered only when the last one
// releases, releasing one runner does not disturb its siblings, and a later derive arms a fresh listener.
func TestSignalRoot_ArmsOncePerProcess(t *testing.T) {
	fake := installFakeSignals(t)
	root := &signalRoot{}

	_, release1 := root.derive(context.Background())
	_, release2 := root.derive(context.Background())
	ctx3, release3 := root.derive(context.Background())
	notifies, stops, _ := fake.counts()
	assert.Equal(t, 1, notifies, "three derived contexts should share one listener")
	assert.Equal(t, 0, stops)

	// Releasing all but one keeps the listener and leaves the survivor untouched
	release1()
	release2()
	notifies, stops, _ = fake.counts()
	assert.Equal(t, 1, notifies)
	assert.Equal(t, 0, stops)
	requireNotDoneFor(t, ctx3, 50*time.Millisecond)

	// Releasing the last one unregisters it
	release3()
	_, stops, mismatched := fake.counts()
	assert.Equal(t, 1, stops)
	assert.Equal(t, 0, mismatched)

	// And the next derive arms a fresh listener
	_, release4 := root.derive(context.Background())
	notifies, _, _ = fake.counts()
	assert.Equal(t, 2, notifies)
	release4()
}

// The first signal unregisters the listener strictly before canceling any derived context, so a second signal is never swallowed. The
// cancellation carries the signal as its cause and still reads as a plain cancellation.
func TestSignalRoot_FirstSignalStopsListeningBeforeCanceling(t *testing.T) {
	fake := installFakeSignals(t)
	root := &signalRoot{}

	ctx1, release1 := root.derive(context.Background())
	defer release1()
	ctx2, release2 := root.derive(context.Background())
	defer release2()

	// Hold Stop open and deliver the signal
	entered, proceed := fake.holdNextStop()
	fake.send(t, syscall.SIGTERM)

	// While Stop is in progress nothing has been canceled yet
	receiveWithin(t, entered, "Stop to be called")
	assert.NoError(t, ctx1.Err(), "canceled before the listener was stopped")
	assert.NoError(t, ctx2.Err(), "canceled before the listener was stopped")

	// Once Stop returns, everything derived is canceled
	close(proceed)
	requireDone(t, ctx1)
	requireDone(t, ctx2)
	for _, ctx := range []context.Context{ctx1, ctx2} {
		assert.ErrorIs(t, context.Cause(ctx), errShutdownSignal)
		assert.ErrorIs(t, context.Cause(ctx), context.Canceled)
	}

	_, stops, mismatched := fake.counts()
	assert.Equal(t, 1, stops)
	assert.Equal(t, 0, mismatched)
}

// A runner started after the first signal, while others are still shutting down, is not canceled by that signal. It is bounded by its
// own parent, as it was when every runner had a listener of its own.
func TestSignalRoot_RunnerStartedDuringShutdownIsNotCanceled(t *testing.T) {
	fake := installFakeSignals(t)
	root := &signalRoot{}

	ctx1, release1 := root.derive(context.Background())
	defer release1()
	fake.send(t, syscall.SIGINT)
	requireDone(t, ctx1)

	parent, cancelParent := context.WithCancel(context.Background())
	defer cancelParent()
	ctx2, release2 := root.derive(parent)
	defer release2()

	requireNotDoneFor(t, ctx2, 100*time.Millisecond)

	// It still follows its parent
	cancelParent()
	requireDone(t, ctx2)
	assert.NotErrorIs(t, context.Cause(ctx2), errShutdownSignal)
}

// Once every runner has released after a signal, the root disarms, and the next derive gets a live context under a fresh listener that
// the next signal cancels.
func TestSignalRoot_ReArmsAfterShutdownCompletes(t *testing.T) {
	fake := installFakeSignals(t)
	root := &signalRoot{}

	ctx1, release1 := root.derive(context.Background())
	fake.send(t, syscall.SIGINT)
	requireDone(t, ctx1)
	release1()

	ctx2, release2 := root.derive(context.Background())
	defer release2()
	notifies, _, _ := fake.counts()
	assert.Equal(t, 2, notifies)
	requireNotDoneFor(t, ctx2, 50*time.Millisecond)

	fake.send(t, syscall.SIGTERM)
	requireDone(t, ctx2)
	assert.ErrorIs(t, context.Cause(ctx2), errShutdownSignal)
}

// Cancellation from the parent context still flows through, and is not reported as a signal
func TestSignalRoot_ParentCancellationPropagates(t *testing.T) {
	_ = installFakeSignals(t)
	root := &signalRoot{}

	parent, cancelParent := context.WithCancel(context.Background())
	ctx, release := root.derive(parent)
	defer release()

	cancelParent()
	requireDone(t, ctx)
	assert.NotErrorIs(t, context.Cause(ctx), errShutdownSignal)
	assert.ErrorIs(t, ctx.Err(), context.Canceled)
}

// Releasing cancels the derived context, so nothing hangs off it after the runner returns
func TestSignalRoot_ReleaseCancelsDerivedContext(t *testing.T) {
	_ = installFakeSignals(t)
	root := &signalRoot{}

	ctx, release := root.derive(context.Background())
	release()
	requireDone(t, ctx)
}

// Runs the shared root through the public Run: sibling and nested runners share one listener, a signal shuts all of them down cleanly
// even when a task returns context.Cause, the root is released and disarmed afterwards, and the next Run arms a fresh listener under a
// context that is not already canceled.
func TestRun_SharesOneSignalListener(t *testing.T) {
	fake := installFakeSignals(t)
	logger := log.NewLogger("silent")

	// Tasks that run until told to stop and report why, the way a context.Cause-aware task would
	untilStopped := func(ctx context.Context) error {
		<-ctx.Done()
		return context.Cause(ctx)
	}
	noop := func(ctx context.Context) error {
		return nil
	}

	inner, err := NewRunner("inner", untilStopped, noop, time.Second, logger)
	require.NoError(t, err)
	sibling, err := NewRunner("sibling", untilStopped, noop, time.Second, logger)
	require.NoError(t, err)
	outer, err := NewRunner("outer", func(ctx context.Context) error { return inner.Run(ctx) }, noop, time.Second, logger)
	require.NoError(t, err)

	results := make(chan error, 2)
	go func() { results <- sibling.Run(context.Background()) }()
	go func() { results <- outer.Run(context.Background()) }()

	// Wait for all three runners, including the nested one, to be running
	require.Eventually(t, func() bool {
		sharedSignalRoot.mu.Lock()
		defer sharedSignalRoot.mu.Unlock()
		return sharedSignalRoot.refs == 3
	}, 2*time.Second, 5*time.Millisecond, "runners did not all derive from the shared root")
	notifies, _, _ := fake.counts()
	assert.Equal(t, 1, notifies, "three runners should share one listener")

	// One signal shuts every runner down cleanly
	fake.send(t, syscall.SIGINT)
	assert.NoError(t, receiveWithin(t, results, "first runner to return"))
	assert.NoError(t, receiveWithin(t, results, "second runner to return"))

	// Everything released and the root disarmed
	sharedSignalRoot.mu.Lock()
	assert.Equal(t, 0, sharedSignalRoot.refs)
	assert.Nil(t, sharedSignalRoot.ctx)
	sharedSignalRoot.mu.Unlock()
	_, stops, mismatched := fake.counts()
	assert.Equal(t, 2, stops, "one stop on the signal, one on disarm")
	assert.Equal(t, 0, mismatched)

	// The next Run arms a fresh listener and starts with a live context
	var startedWith error
	fresh, err := NewRunner("fresh", func(ctx context.Context) error {
		startedWith = ctx.Err()
		return nil
	}, noop, time.Second, logger)
	require.NoError(t, err)
	assert.NoError(t, fresh.Run(context.Background()))
	assert.NoError(t, startedWith)
	notifies, _, _ = fake.counts()
	assert.Equal(t, 2, notifies)
}

// A signal shuts down every runner under a MultiRunner, which itself registers no listener of its own, and the MultiRunner reports
// a clean exit. Replaces a test that sent a real SIGINT to the test process.
func TestMultiRunner_ShutsDownOnSignal(t *testing.T) {
	fake := installFakeSignals(t)
	logger := log.NewLogger("silent")

	untilStopped := func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}
	noop := func(ctx context.Context) error {
		return nil
	}

	const runnerCount = 3
	runners := make([]Runner, 0, runnerCount)
	for i := 0; i < runnerCount; i++ {
		r, err := NewRunner(fmt.Sprintf("unit-test-%d", i), untilStopped, noop, time.Second, logger)
		require.NoError(t, err)
		runners = append(runners, r)
	}
	multi := NewMultiRunner("unit-test", runners, logger)

	resultCh := make(chan error, 1)
	go func() {
		resultCh <- multi.Run(context.Background())
	}()

	// Every runner derives from the shared root, and there is still exactly one listener
	require.Eventually(t, func() bool {
		sharedSignalRoot.mu.Lock()
		defer sharedSignalRoot.mu.Unlock()
		return sharedSignalRoot.refs == runnerCount
	}, 2*time.Second, 5*time.Millisecond, "runners did not all derive from the shared root")
	notifies, _, _ := fake.counts()
	assert.Equal(t, 1, notifies)

	// One signal shuts them all down cleanly
	fake.send(t, syscall.SIGTERM)
	assert.NoError(t, receiveWithin(t, resultCh, "multi runner to return"))

	sharedSignalRoot.mu.Lock()
	assert.Equal(t, 0, sharedSignalRoot.refs)
	sharedSignalRoot.mu.Unlock()
}

// Set in the child process of TestRun_SecondSignalTerminatesProcess
const secondSignalChildEnv = "CORE_RUNNER_SECOND_SIGNAL_CHILD"

// The central claim, against real signals: a process whose runner is stuck in cleanup after the first SIGINT is terminated by the second
// one. Re-executes the test binary as a child that runs a runner with a cleanup that never returns.
func TestRun_SecondSignalTerminatesProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("signal disposition is not applicable on windows")
	}
	if os.Getenv(secondSignalChildEnv) == "1" {
		runSecondSignalChild()
		return
	}

	child := exec.Command(os.Args[0], "-test.run=^TestRun_SecondSignalTerminatesProcess$") //nolint:gosec // G204: this is test code
	child.Env = append(os.Environ(), secondSignalChildEnv+"=1")
	stderr := &lockedBuffer{}
	child.Stderr = stderr
	stdout, err := child.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, child.Start())
	t.Cleanup(func() { _ = child.Process.Kill() })

	// Relay the child's progress lines
	lines := make(chan string, 16)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	waitForLine := func(want string) {
		t.Helper()
		for {
			select {
			case line, ok := <-lines:
				require.True(t, ok, "child closed stdout before printing %q, stderr: %s", want, stderr.String())
				if strings.Contains(line, want) {
					return
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("timed out waiting for child to print %q, stderr: %s", want, stderr.String())
			}
		}
	}

	// First signal: the runner starts shutting down and gets stuck in cleanup
	waitForLine("child ready")
	require.NoError(t, child.Process.Signal(syscall.SIGINT))
	waitForLine("child stopping")

	// Second signal: the process must die, since the listener has been stopped
	require.NoError(t, child.Process.Signal(syscall.SIGINT))

	waited := make(chan error, 1)
	go func() { waited <- child.Wait() }()
	waitErr := receiveWithin(t, waited, "child to exit")

	var exitErr *exec.ExitError
	require.ErrorAs(t, waitErr, &exitErr, "child should have been terminated by the second signal, stderr: %s", stderr.String())
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	require.True(t, ok)
	assert.True(t, status.Signaled(), "child exited normally instead of being terminated, stderr: %s", stderr.String())
	assert.Equal(t, syscall.SIGINT, status.Signal())
}

// A bytes.Buffer that is safe to read while exec is still writing the child's stderr into it
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Runs a runner whose cleanup never returns, reporting progress on stdout. Only ever ends when the process is terminated.
func runSecondSignalChild() {
	logger := log.NewLogger("silent")

	task := func(ctx context.Context) error {
		fmt.Println("child ready")
		<-ctx.Done()
		fmt.Println("child stopping")
		return ctx.Err()
	}
	stuckCleanup := func(ctx context.Context) error {
		select {}
	}

	r, err := NewRunner("child", task, stuckCleanup, time.Minute, logger)
	if err != nil {
		fmt.Println("child failed to build runner:", err)
		os.Exit(3)
	}
	_ = r.Run(context.Background())

	// If Run returns, the second signal did not terminate the process
	fmt.Println("child exited normally")
	os.Exit(4)
}
