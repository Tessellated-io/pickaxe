package task

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"google.golang.org/grpc"

	"github.com/tessellated-io/fractal/core/log"
	"github.com/tessellated-io/fractal/core/nettrack"
	"github.com/tessellated-io/fractal/core/runner"
)

// Runs a grpc server. On shutdown, Cleanup drains in-flight RPCs via GracefulStop for as long as its context allows, then stops the
// server forcefully if any are still running.
//
// The server binds in Start, on a listener from the nettrack.ConnFactory the task was built with, and stopping the server closes that
// listener. The factory is what instruments every connection the server accepts. The per-RPC metrics are interceptors and a stats
// handler on the server itself, which the caller installs when building it.
//
// The task is single-use: a grpc.Server cannot serve again after it has been stopped, so a second Start returns ErrAlreadyStarted.
type Grpc struct {
	name string

	server      *grpc.Server
	listenPort  uint16
	connFactory *nettrack.ConnFactory

	// Set by the first Start; a later Start is refused
	started atomic.Bool

	logger *log.Logger
}

var _ runner.Task = (*Grpc)(nil)

// Creates a grpc server task that serves server on listenPort, on a listener from connFactory.
//
// The server is built by the caller, with whatever options and interceptors it needs; the task only binds and drives it. The connection
// factory is required, and it is the only way the task binds: it is meant to be the metrics connection factory, so that the bytes of
// every connection the server accepts are counted. The task takes it by its concrete type, which is why the factory lives in
// core/nettrack rather than core/metrics.
func NewGrpc(name string, server *grpc.Server, listenPort uint16, connFactory *nettrack.ConnFactory, logger *log.Logger) (*Grpc, error) {
	if server == nil {
		return nil, errors.New("server must not be nil")
	}
	if connFactory == nil {
		return nil, errors.New("connection factory must not be nil")
	}

	g := &Grpc{
		name:        name,
		server:      server,
		listenPort:  listenPort,
		connFactory: connFactory,
		logger:      logger.With("grpc_server_runnable", name, "port", listenPort),
	}

	return g, nil
}

func (g *Grpc) Name() string {
	return g.name
}

func (g *Grpc) Start(ctx context.Context) error {
	// A grpc.Server cannot serve again once it has been stopped, so refuse a second run up front
	if !g.started.CompareAndSwap(false, true) {
		return fmt.Errorf("grpc server %s: %w", g.name, ErrAlreadyStarted)
	}

	g.logger.Info("starting a grpc server")

	// Channel to plumb back errors
	errCh := make(chan error, 1)

	// Asynchronously run the server
	go func() {
		// Bind on a listener from the factory. Serve takes ownership of it: Stop and GracefulStop close it, and a server that has
		// already been stopped closes it and returns ErrServerStopped.
		listener, err := g.connFactory.Listen("tcp", fmt.Sprintf(":%d", g.listenPort))
		if err != nil {
			errCh <- fmt.Errorf("unable to listen for grpc server %s on :%d: %w", g.name, g.listenPort, err)
			return
		}

		// Run server, plumb back any errors
		err = g.server.Serve(listener)
		errCh <- err
	}()
	g.logger.Info("started grpc server")

	// Listen for either an error from the server (returns err unless stop/graceful stop are called, and that won't happen till cleanup) or
	// when running context is canceled.
	select {
	case <-ctx.Done():
		g.logger.Info("server got shutdown signal from context", "err", ctx.Err())
		return ctx.Err()
	case err := <-errCh:
		// Serve returns nil only after Stop or GracefulStop. Cleanup calls those after this has returned, so a nil here means the
		// server was stopped by something other than Cleanup.
		if err == nil {
			g.logger.Warn("grpc server stopped outside of cleanup")
		} else {
			g.logger.Error("grpc server terminated with error", "err", err)
		}

		return err
	}
}

func (g *Grpc) Cleanup(ctx context.Context) error {
	g.logger.Info("gracefully stopping grpc server")

	// GracefulStop stops accepting new connections and RPCs, then blocks until every in-flight RPC has finished, which a long-lived
	// stream may never do. So it runs on its own goroutine and ctx bounds it. If ctx ends first, Stop closes the remaining connections,
	// which also lets GracefulStop return, so the server does not outlive the task.
	gracefulStopDone := make(chan struct{})
	go func() {
		g.server.GracefulStop()
		close(gracefulStopDone)
	}()

	select {
	case <-gracefulStopDone:
		g.logger.Info("grpc server successfully stopped")
		return nil
	case <-ctx.Done():
		g.logger.Error("grpc server did not drain in time, stopping it forcefully", "error", ctx.Err())
		g.server.Stop()
		<-gracefulStopDone

		// A forced stop is a failed drain, with RPCs cut off, and it is reported as such rather than as a context error: a runner that
		// is itself stopping treats a context error from its task as a clean exit, so the plain ctx error would let an enclosing runner
		// report a cut-off drain as a clean shutdown.
		return fmt.Errorf("grpc server %s did not drain before its cleanup context ended and was stopped forcefully: %v", g.name, ctx.Err())
	}
}
