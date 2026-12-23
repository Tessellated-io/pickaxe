package task_test

import (
	"context"
	"fmt"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/tessellated-io/fractal/core/nettrack"
	"github.com/tessellated-io/fractal/core/runner"
	"github.com/tessellated-io/fractal/core/runner/task"
)

// Blocks until something is accepting TCP connections on the port
func waitForPort(tb testing.TB, port uint16, what string) {
	tb.Helper()

	require.Eventually(tb, func() bool {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 50*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	}, 2*time.Second, 10*time.Millisecond, "%s did not start listening", what)
}

// A grpc server that serves the standard health service
func newHealthGrpcServer() *grpc.Server {
	server := grpc.NewServer()
	healthpb.RegisterHealthServer(server, health.NewServer())

	return server
}

// Runs a grpc server that serves the standard health service in a runner on the given context, and blocks until it accepts
// connections. Returns a fn that cancels the runner's context and a channel that receives the runner's result.
func startGrpcRunner(tb testing.TB, ctx context.Context, port uint16, cleanupTimeout time.Duration) (context.CancelFunc, <-chan error) {
	tb.Helper()

	grpcTask, err := task.NewGrpc("unit-test", newHealthGrpcServer(), port, untrackedFactory(), logger)
	require.NoError(tb, err)

	return runGrpcTask(tb, ctx, grpcTask, port, cleanupTimeout)
}

// Runs a grpc task in a runner on the given context and blocks until the server is accepting connections
func runGrpcTask(tb testing.TB, ctx context.Context, grpcTask *task.Grpc, port uint16, cleanupTimeout time.Duration) (context.CancelFunc, <-chan error) {
	tb.Helper()

	grpcRunner, err := runner.NewRunnerWithTask(grpcTask, cleanupTimeout, logger)
	require.NoError(tb, err)

	ctx, cancel := context.WithCancel(ctx)
	resultCh := make(chan error, 1)
	go func() {
		resultCh <- grpcRunner.Run(ctx)
	}()

	waitForPort(tb, port, "grpc server")

	return cancel, resultCh
}

// Opens a health Watch stream against the server and waits for its first message, so the stream is known to be in flight on the
// server. The stream stays open until ctx ends or the server ends it.
func openHealthWatch(tb testing.TB, ctx context.Context, port uint16) healthpb.Health_WatchClient {
	tb.Helper()

	conn, err := grpc.NewClient(fmt.Sprintf("127.0.0.1:%d", port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(tb, err)
	tb.Cleanup(func() { _ = conn.Close() })

	stream, err := healthpb.NewHealthClient(conn).Watch(ctx, &healthpb.HealthCheckRequest{})
	require.NoError(tb, err)

	// The first message is the current status, sent as soon as the server has the stream
	_, err = stream.Recv()
	require.NoError(tb, err)

	return stream
}

// Makes one health Check call against the server over a connection of its own, which is closed before returning
func checkHealth(tb testing.TB, ctx context.Context, port uint16) healthpb.HealthCheckResponse_ServingStatus {
	tb.Helper()

	conn, err := grpc.NewClient(fmt.Sprintf("127.0.0.1:%d", port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(tb, err)
	defer func() { _ = conn.Close() }()

	response, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	require.NoError(tb, err)

	return response.GetStatus()
}

// A shutdown must let a stream that is in flight finish on its own rather than cutting it off, and complete once it has.
func TestGrpc_CleanupWaitsForInFlightStreams(t *testing.T) {
	port := freePort(t)
	cancelRunner, resultCh := startGrpcRunner(t, t.Context(), port, 2*time.Second)

	// Open a stream that stays up until the client ends it
	streamCtx, endStream := context.WithCancel(t.Context())
	defer endStream()
	_ = openHealthWatch(t, streamCtx, port)

	// Shut the runner down while the stream is up. The drain must wait for it, so the runner must not have returned yet.
	cancelRunner()
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-resultCh:
		t.Fatalf("runner returned while a stream was still in flight: %v", err)
	default:
	}

	// End the stream from the client. The drain completes and the shutdown is clean.
	endStream()
	assert.NoError(t, waitFor(t, resultCh, "runner to exit"))
}

// If a stream does not finish within the drain, Cleanup must stop the server forcefully once its context ends, so a long-lived stream
// cannot keep the server alive past the task.
func TestGrpc_CleanupStopsStreamsThatOutliveTheDrain(t *testing.T) {
	port := freePort(t)
	cleanupTimeout := 200 * time.Millisecond
	cancelRunner, resultCh := startGrpcRunner(t, t.Context(), port, cleanupTimeout)

	// Open a stream and never end it from the client
	stream := openHealthWatch(t, t.Context(), port)

	// Shut down. The drain cannot finish while the stream is up, so Cleanup must give up after its timeout and stop the server.
	shutdownStart := time.Now()
	cancelRunner()

	// The runner reports the failed drain, and only after the drain was given its full timeout. It is reported as the runner's cleanup
	// timeout or as the task's own drain error, whichever the runner saw first, and neither may read as a context error: an enclosing
	// runner that is itself stopping would sanitize one to a clean exit.
	err := waitFor(t, resultCh, "runner to exit")
	assert.Error(t, err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, context.Canceled)
	assert.NotErrorIs(t, err, runner.ErrTaskDidNotStop)
	assert.GreaterOrEqual(t, time.Since(shutdownStart), cleanupTimeout)

	// And the server ended the stream rather than leaving it up. Without the forced stop this never returns.
	recvErrCh := make(chan error, 1)
	go func() {
		_, err := stream.Recv()
		recvErrCh <- err
	}()
	assert.Error(t, waitFor(t, recvErrCh, "server to end the stream"))
}

// The error Cleanup returns for a drain it had to cut off must not be a context error, even though it is its context that ended: an
// enclosing runner that is itself stopping treats a context error from its task as a clean exit, and would report the forced stop as a
// clean shutdown. Cleanup is driven by hand here, in the runner's order, so the assertion is on the task's own error rather than on
// whichever of the task's and the runner's cleanup timeout errors the runner happened to see first.
func TestGrpc_CutOffDrainIsNotReportedAsAContextError(t *testing.T) {
	port := freePort(t)
	grpcTask, err := task.NewGrpc("unit-test", newHealthGrpcServer(), port, untrackedFactory(), logger)
	require.NoError(t, err)

	// Start the task, then open a stream that is never ended from the client, so the drain cannot finish
	startCtx, cancelStart := context.WithCancel(t.Context())
	startResultCh := make(chan error, 1)
	go func() {
		startResultCh <- grpcTask.Start(startCtx)
	}()
	waitForPort(t, port, "grpc server")
	_ = openHealthWatch(t, t.Context(), port)

	// Stop it the way a runner does: cancel Start's context, then run Cleanup on a budget of its own
	cancelStart()
	cleanupCtx, cancelCleanup := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancelCleanup()
	err = grpcTask.Cleanup(cleanupCtx)

	// The drain was cut off. That is a failure, and not one that reads as a context error.
	assert.Error(t, err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.NotErrorIs(t, err, context.Canceled)
	assert.ErrorContains(t, err, "did not drain")

	// Start's own result is beside the point here. Just make sure it has returned before the test ends.
	_ = waitFor(t, startResultCh, "Start to return")
}

// The task wraps a grpc.Server, which cannot serve again once stopped, so a second Start is refused up front rather than failing
// obscurely inside grpc
func TestGrpc_RefusesASecondStart(t *testing.T) {
	port := freePort(t)
	grpcTask, err := task.NewGrpc("unit-test", newHealthGrpcServer(), port, untrackedFactory(), logger)
	require.NoError(t, err)

	// First run: serve, then shut down cleanly
	cancel, resultCh := runGrpcTask(t, t.Context(), grpcTask, port, 2*time.Second)
	cancel()
	require.NoError(t, waitFor(t, resultCh, "runner to exit"))

	// A second start is refused immediately
	err = grpcTask.Start(t.Context())
	assert.ErrorIs(t, err, task.ErrAlreadyStarted)
}

// The server serves on connections from the factory it was built with: the bytes of the RPC and its response are reported to the
// factory's tracker, tagged with the client, and shutting down closes the listener the factory bound. This is what makes every accepted
// connection instrumented when the factory is the metrics one.
func TestGrpc_ServesOnConnectionsFromItsFactory(t *testing.T) {
	port := freePort(t)
	tracker := &recordingTracker{}
	grpcTask, err := task.NewGrpc("unit-test", newHealthGrpcServer(), port, nettrack.NewConnFactory(tracker), logger)
	require.NoError(t, err)

	cancel, resultCh := runGrpcTask(t, t.Context(), grpcTask, port, 2*time.Second)

	// The RPC and its response moved over a connection the factory's listener accepted, so both directions were reported against the
	// client
	assert.Equal(t, healthpb.HealthCheckResponse_SERVING, checkHealth(t, t.Context(), port))

	// The client can receive the response before its write report is recorded. GracefulStop waits for the transport writers to exit,
	// so wait for successful shutdown before inspecting the final reports, and verify that it closes the listener the factory bound.
	cancel()
	require.NoError(t, waitFor(t, resultCh, "runner to exit"))
	waitForPortClosed(t, port, "grpc server")

	reads, writes := tracker.snapshot()
	assertLoopbackReports(t, reads)
	assertLoopbackReports(t, writes)
}

// A port the factory cannot bind fails the task, and the runner reports the bind error
func TestGrpc_ReportsAFailureToListen(t *testing.T) {
	port := freePort(t)
	occupyPort(t, port)

	grpcTask, err := task.NewGrpc("unit-test", newHealthGrpcServer(), port, untrackedFactory(), logger)
	require.NoError(t, err)
	grpcRunner, err := runner.NewRunnerWithTask(grpcTask, 2*time.Second, logger)
	require.NoError(t, err)

	err = grpcRunner.Run(t.Context())
	assert.ErrorIs(t, err, syscall.EADDRINUSE)
	assert.ErrorContains(t, err, "unable to listen")
}

// The task refuses a nil connection factory up front rather than failing in Start
func TestNewGrpc_RejectsNilConnFactory(t *testing.T) {
	grpcTask, err := task.NewGrpc("unit-test", newHealthGrpcServer(), 12345, nil, logger)
	assert.Error(t, err)
	assert.Nil(t, grpcTask)
}

// The task refuses a nil server up front rather than panicking in Start
func TestNewGrpc_RejectsNilServer(t *testing.T) {
	grpcTask, err := task.NewGrpc("unit-test", nil, 12345, untrackedFactory(), logger)
	assert.Error(t, err)
	assert.Nil(t, grpcTask)
}
