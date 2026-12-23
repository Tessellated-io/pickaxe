package task_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/fractal/core/nettrack"
	"github.com/tessellated-io/fractal/core/runner"
	"github.com/tessellated-io/fractal/core/runner/task"
	"github.com/tessellated-io/fractal/core/safeconv"
)

const httpTestPath = "/core-runner-task-http-test"

// A tracker that discards what it is told. The tasks only serve on connections from a nettrack.ConnFactory, so tests that are not about
// traffic build theirs on this.
type discardTracker struct{}

func (discardTracker) AddRawBytesRead(int, string)    {}
func (discardTracker) AddRawBytesWritten(int, string) {}

// A factory whose connections report to nowhere, for tests that are not about traffic
func untrackedFactory() *nettrack.ConnFactory {
	return nettrack.NewConnFactory(discardTracker{})
}

// Mounts the handler at httpTestPath on a mux of its own, so each test serves exactly the handler it built
func atTestPath(handler http.HandlerFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(httpTestPath, handler)
	return mux
}

// Finds a free port for the server to listen on
func freePort(tb testing.TB) uint16 {
	tb.Helper()

	listener, err := net.Listen("tcp", ":0") //nolint:gosec // G102: take any port
	require.NoError(tb, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(tb, listener.Close())

	casted, err := safeconv.IntToUint16(port)
	require.NoError(tb, err)

	return casted
}

// Runs the http task serving the handler with the default timeouts in a runner on the given context, and blocks until the server is
// accepting connections. Returns a fn that cancels the runner's context and a channel that receives the runner's result.
func startHttpRunner(tb testing.TB, ctx context.Context, port uint16, handler http.Handler, cleanupTimeout time.Duration) (context.CancelFunc, <-chan error) {
	tb.Helper()

	httpTask, err := task.NewHttp("unit-test", port, handler, untrackedFactory(), logger)
	require.NoError(tb, err)

	return runHttpTask(tb, ctx, httpTask, port, cleanupTimeout)
}

// Like startHttpRunner, with explicit server timeouts
func startHttpRunnerWithTimeouts(tb testing.TB, ctx context.Context, port uint16, handler http.Handler, readTimeout, writeTimeout, idleTimeout, cleanupTimeout time.Duration) (context.CancelFunc, <-chan error) {
	tb.Helper()

	httpTask, err := task.NewHttpWithTimeouts("unit-test", port, handler, untrackedFactory(), readTimeout, writeTimeout, idleTimeout, logger)
	require.NoError(tb, err)

	return runHttpTask(tb, ctx, httpTask, port, cleanupTimeout)
}

// Runs an http task in a runner on the given context and blocks until the server is accepting connections
func runHttpTask(tb testing.TB, ctx context.Context, httpTask *task.Http, port uint16, cleanupTimeout time.Duration) (context.CancelFunc, <-chan error) {
	tb.Helper()

	httpRunner, err := runner.NewRunnerWithTask(httpTask, cleanupTimeout, logger)
	require.NoError(tb, err)

	ctx, cancel := context.WithCancel(ctx)
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- httpRunner.Run(ctx)
	}()

	waitForPort(tb, port, "http server")

	return cancel, resultCh
}

// Sends a GET to the test handler on a background goroutine and returns a channel that receives the response status, or 0 on error
func sendTestRequest(tb testing.TB, port uint16) <-chan int {
	tb.Helper()

	return sendTestRequestTo(tb, port, httpTestPath)
}

// Sends a GET to the path on a background goroutine and returns a channel that receives the response status, or 0 on error
func sendTestRequestTo(tb testing.TB, port uint16, path string) <-chan int {
	tb.Helper()

	statusCh := make(chan int, 1)
	go func() {
		url := fmt.Sprintf("http://127.0.0.1:%d%s", port, path)
		req, err := http.NewRequestWithContext(tb.Context(), http.MethodGet, url, nil)
		if err != nil {
			statusCh <- 0
			return
		}

		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			statusCh <- 0
			return
		}
		_ = resp.Body.Close()
		statusCh <- resp.StatusCode
	}()

	return statusCh
}

// Waits for a signal, failing the test if it does not arrive in time
func waitFor[T any](tb testing.TB, ch <-chan T, what string) T {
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

// A shutdown must let a request that is in flight finish rather than canceling its context out from under it.
func TestHttp_ShutdownDrainsInFlightRequests(t *testing.T) {
	// Handler that blocks until the test releases it. If its context is canceled first, it reports that instead.
	requestStarted := make(chan struct{}, 1)
	release := make(chan struct{})
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		requestStarted <- struct{}{}

		select {
		case <-release:
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})

	port := freePort(t)
	cancel, resultCh := startHttpRunner(t, t.Context(), port, handler, 2*time.Second)

	// Send a request and wait for the handler to pick it up
	statusCh := sendTestRequest(t, port)
	waitFor(t, requestStarted, "handler to start")

	// Shut the runner down while the request is in flight, and give Shutdown a moment to begin draining
	cancel()
	time.Sleep(100 * time.Millisecond)

	// Now let the handler finish. Had the shutdown canceled its context, it would already have returned 503.
	close(release)

	// The client should get the handler's response
	assert.Equal(t, http.StatusOK, waitFor(t, statusCh, "response"))

	// And the shutdown should be clean
	assert.NoError(t, waitFor(t, resultCh, "runner to exit"))
}

// If a request does not finish within the drain, Cleanup must cancel it once Shutdown gives up, so a stuck handler cannot outlive the task.
func TestHttp_CleanupCancelsRequestsThatOutliveTheDrain(t *testing.T) {
	// Handler that only returns once its context is canceled
	requestStarted := make(chan struct{}, 1)
	handlerDone := make(chan struct{}, 1)
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		requestStarted <- struct{}{}

		<-r.Context().Done()
		w.WriteHeader(http.StatusServiceUnavailable)
		handlerDone <- struct{}{}
	})

	port := freePort(t)
	cleanupTimeout := 200 * time.Millisecond
	cancel, resultCh := startHttpRunner(t, t.Context(), port, handler, cleanupTimeout)

	// Send a request the handler will never finish on its own
	_ = sendTestRequest(t, port)
	waitFor(t, requestStarted, "handler to start")

	// Shut down. Shutdown cannot drain this request, so it gives up after the cleanup timeout and Cleanup cancels the request.
	shutdownStart := time.Now()
	cancel()

	// The handler must be released by that cancellation, and only after the drain was given its full timeout
	waitFor(t, handlerDone, "handler to be canceled")
	assert.GreaterOrEqual(t, time.Since(shutdownStart), cleanupTimeout)

	// The runner reports the failed drain. It is reported as the runner's cleanup timeout or as the task's own drain error, whichever
	// the runner saw first, and neither may read as a context error: an enclosing runner that is itself stopping would sanitize one to
	// a clean exit.
	err := waitFor(t, resultCh, "runner to exit")
	assert.Error(t, err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, context.Canceled)
	assert.NotErrorIs(t, err, runner.ErrTaskDidNotStop)
}

// The error Cleanup returns for a drain it had to cut off must not be a context error, even though it is its context that ended: an
// enclosing runner that is itself stopping treats a context error from its task as a clean exit, and would report the cut-off drain as a
// clean shutdown. Cleanup is driven by hand here, in the runner's order, so the assertion is on the task's own error rather than on
// whichever of the task's and the runner's cleanup timeout errors the runner happened to see first.
func TestHttp_CutOffDrainIsNotReportedAsAContextError(t *testing.T) {
	// Handler that only returns once its context is canceled
	requestStarted := make(chan struct{}, 1)
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		requestStarted <- struct{}{}

		<-r.Context().Done()
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	port := freePort(t)
	httpTask, err := task.NewHttp("unit-test", port, handler, untrackedFactory(), logger)
	require.NoError(t, err)

	// Start the task, then send a request the handler never finishes on its own, so the drain cannot complete
	startCtx, cancelStart := context.WithCancel(t.Context())
	startResultCh := make(chan error, 1)
	go func() {
		startResultCh <- httpTask.Start(startCtx)
	}()
	waitForPort(t, port, "http server")
	_ = sendTestRequest(t, port)
	waitFor(t, requestStarted, "handler to start")

	// Stop it the way a runner does: cancel Start's context, then run Cleanup on a budget of its own
	cancelStart()
	cleanupCtx, cancelCleanup := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancelCleanup()
	err = httpTask.Cleanup(cleanupCtx)

	// The drain was cut off. That is a failure, and not one that reads as a context error.
	assert.Error(t, err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "did not drain")

	// Start's own result is beside the point here. Just make sure it has returned before the test ends.
	_ = waitFor(t, startResultCh, "Start to return")
}

// Request contexts carry the values of the Start context, which the runner derives from the caller's context.
func TestHttp_RequestContextInheritsStartContextValues(t *testing.T) {
	type ctxKey struct{}
	ctx := context.WithValue(t.Context(), ctxKey{}, "inherited")

	// Handler reports the value it sees on the request context
	seenCh := make(chan string, 1)
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		value, _ := r.Context().Value(ctxKey{}).(string)
		seenCh <- value
		w.WriteHeader(http.StatusOK)
	})

	port := freePort(t)
	cancel, resultCh := startHttpRunner(t, ctx, port, handler, 2*time.Second)

	// The request should see the value from the caller's context
	statusCh := sendTestRequest(t, port)
	assert.Equal(t, http.StatusOK, waitFor(t, statusCh, "response"))
	assert.Equal(t, "inherited", waitFor(t, seenCh, "handler to report the value"))

	// And shut down cleanly
	cancel()
	assert.NoError(t, waitFor(t, resultCh, "runner to exit"))
}

// The task refuses a nil handler rather than silently serving http.DefaultServeMux
func TestNewHttp_RejectsNilHandler(t *testing.T) {
	httpTask, err := task.NewHttp("unit-test", 12345, nil, untrackedFactory(), logger)
	assert.Error(t, err)
	assert.Nil(t, httpTask)
}

// The task refuses a nil connection factory up front rather than failing in Start
func TestNewHttp_RejectsNilConnFactory(t *testing.T) {
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {})

	httpTask, err := task.NewHttp("unit-test", 12345, handler, nil, logger)
	assert.Error(t, err)
	assert.Nil(t, httpTask)
}

// The task refuses a zero or negative timeout rather than silently running with no timeout at all
func TestNewHttp_RejectsNonPositiveTimeouts(t *testing.T) {
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {})

	badTimeouts := []struct {
		name         string
		readTimeout  time.Duration
		writeTimeout time.Duration
		idleTimeout  time.Duration
	}{
		{"zero read", 0, task.DefaultHttpWriteTimeout, task.DefaultHttpIdleTimeout},
		{"negative read", -time.Second, task.DefaultHttpWriteTimeout, task.DefaultHttpIdleTimeout},
		{"zero write", task.DefaultHttpReadTimeout, 0, task.DefaultHttpIdleTimeout},
		{"negative write", task.DefaultHttpReadTimeout, -time.Second, task.DefaultHttpIdleTimeout},
		{"zero idle", task.DefaultHttpReadTimeout, task.DefaultHttpWriteTimeout, 0},
		{"negative idle", task.DefaultHttpReadTimeout, task.DefaultHttpWriteTimeout, -time.Second},
	}

	for _, bad := range badTimeouts {
		t.Run(bad.name, func(t *testing.T) {
			httpTask, err := task.NewHttpWithTimeouts("unit-test", 12345, handler, untrackedFactory(), bad.readTimeout, bad.writeTimeout, bad.idleTimeout, logger)
			assert.Error(t, err)
			assert.Nil(t, httpTask)
		})
	}
}

// The configured write timeout reaches the server. It includes handler time, so a handler that runs past it has its response cut off
// and the client sees a closed connection instead of a status.
func TestHttp_WriteTimeoutBoundsHandlers(t *testing.T) {
	writeTimeout := 100 * time.Millisecond

	// Handler that takes several write timeouts to respond. Under the default write timeout this would be a 200.
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * writeTimeout)
		w.WriteHeader(http.StatusOK)
	})

	port := freePort(t)
	cancel, resultCh := startHttpRunnerWithTimeouts(t, t.Context(), port, handler, task.DefaultHttpReadTimeout, writeTimeout, task.DefaultHttpIdleTimeout, 2*time.Second)

	// The client gets no response
	assert.Equal(t, 0, waitFor(t, sendTestRequest(t, port), "client to give up on the response"))

	cancel()
	assert.NoError(t, waitFor(t, resultCh, "runner to exit"))
}

// A path can only be registered on http.DefaultServeMux once per process
var defaultMuxRouteOnce sync.Once

const defaultMuxTestPath = "/core-runner-task-http-test-default-mux"

// The server serves exactly the handler it was given: its route is served, and a route registered on http.DefaultServeMux is not.
func TestHttp_ServesOnlyTheGivenHandler(t *testing.T) {
	defaultMuxRouteOnce.Do(func() {
		http.HandleFunc(defaultMuxTestPath, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	})
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	port := freePort(t)
	cancel, resultCh := startHttpRunner(t, t.Context(), port, handler, 2*time.Second)

	assert.Equal(t, http.StatusOK, waitFor(t, sendTestRequestTo(t, port, httpTestPath), "response from the given handler"))
	assert.Equal(t, http.StatusNotFound, waitFor(t, sendTestRequestTo(t, port, defaultMuxTestPath), "response for the default mux route"))

	cancel()
	assert.NoError(t, waitFor(t, resultCh, "runner to exit"))
}

// The task wraps an http.Server, which cannot serve again after Shutdown, so a second Start is refused up front rather than failing
// obscurely inside net/http
func TestHttp_RefusesASecondStart(t *testing.T) {
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	port := freePort(t)
	httpTask, err := task.NewHttp("unit-test", port, handler, untrackedFactory(), logger)
	require.NoError(t, err)

	// First run: serve, then shut down cleanly
	cancel, resultCh := runHttpTask(t, t.Context(), httpTask, port, 2*time.Second)
	assert.Equal(t, http.StatusOK, waitFor(t, sendTestRequest(t, port), "response"))
	cancel()
	require.NoError(t, waitFor(t, resultCh, "runner to exit"))

	// A second start is refused immediately
	err = httpTask.Start(t.Context())
	assert.ErrorIs(t, err, task.ErrAlreadyStarted)
}

// One report of bytes read or written, and the peer it was tagged with
type byteReport struct {
	size     int
	peerAddr string
}

// A tracker that records what the connections a factory hands out report to it
type recordingTracker struct {
	mu     sync.Mutex
	reads  []byteReport
	writes []byteReport
}

func (r *recordingTracker) AddRawBytesRead(size int, peerAddr string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.reads = append(r.reads, byteReport{size: size, peerAddr: peerAddr})
}

func (r *recordingTracker) AddRawBytesWritten(size int, peerAddr string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.writes = append(r.writes, byteReport{size: size, peerAddr: peerAddr})
}

func (r *recordingTracker) snapshot() (reads, writes []byteReport) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]byteReport(nil), r.reads...), append([]byteReport(nil), r.writes...)
}

// Every report must be tagged with a loopback peer, which is where the test clients connect from, and together they must carry some
// bytes. Exact byte counts are nettrack's own tests' concern.
func assertLoopbackReports(t *testing.T, reports []byteReport) {
	t.Helper()

	require.NotEmpty(t, reports)
	total := 0
	for _, report := range reports {
		assert.True(t, strings.HasPrefix(report.peerAddr, "127.0.0.1:"), "report tagged with %q, which is not a loopback peer", report.peerAddr)
		total += report.size
	}
	assert.Positive(t, total)
}

// Blocks until nothing accepts TCP connections on the port any more
func waitForPortClosed(tb testing.TB, port uint16, what string) {
	tb.Helper()

	require.Eventually(tb, func() bool {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 50*time.Millisecond)
		if err != nil {
			return true
		}
		_ = conn.Close()
		return false
	}, 2*time.Second, 10*time.Millisecond, "%s did not stop listening", what)
}

// Binds the port so that a task cannot, and releases it when the test ends
func occupyPort(tb testing.TB, port uint16) {
	tb.Helper()

	occupant, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	require.NoError(tb, err)
	tb.Cleanup(func() { _ = occupant.Close() })
}

// The server serves on connections from the factory it was built with: the bytes of the request and the response are reported to the
// factory's tracker, tagged with the client, and shutting down closes the listener the factory bound. This is what makes every accepted
// connection instrumented when the factory is the metrics one.
func TestHttp_ServesOnConnectionsFromItsFactory(t *testing.T) {
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	port := freePort(t)
	tracker := &recordingTracker{}
	httpTask, err := task.NewHttp("unit-test", port, handler, nettrack.NewConnFactory(tracker), logger)
	require.NoError(t, err)

	cancel, resultCh := runHttpTask(t, t.Context(), httpTask, port, 2*time.Second)

	// The request and its response moved over a connection the factory's listener accepted, so both directions were reported against
	// the client
	assert.Equal(t, http.StatusOK, waitFor(t, sendTestRequest(t, port), "response"))

	// The client can receive the response before Conn.Write records its bytes. Shutdown drains active requests; net/http marks a
	// keep-alive connection idle only after the response flush returns. Wait for successful shutdown before inspecting the tracker,
	// and verify that it closes the listener the factory bound.
	cancel()
	require.NoError(t, waitFor(t, resultCh, "runner to exit"))
	waitForPortClosed(t, port, "http server")

	reads, writes := tracker.snapshot()
	assertLoopbackReports(t, reads)
	assertLoopbackReports(t, writes)
}

// A port the factory cannot bind fails the task, and the runner reports the bind error
func TestHttp_ReportsAFailureToListen(t *testing.T) {
	handler := atTestPath(func(w http.ResponseWriter, r *http.Request) {})
	port := freePort(t)
	occupyPort(t, port)

	httpTask, err := task.NewHttp("unit-test", port, handler, untrackedFactory(), logger)
	require.NoError(t, err)
	httpRunner, err := runner.NewRunnerWithTask(httpTask, 2*time.Second, logger)
	require.NoError(t, err)

	err = httpRunner.Run(t.Context())
	assert.ErrorIs(t, err, syscall.EADDRINUSE)
	assert.ErrorContains(t, err, "unable to listen")
}
