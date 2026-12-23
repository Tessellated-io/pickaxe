package task

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	corecontext "github.com/tessellated-io/fractal/core/context"
	"github.com/tessellated-io/fractal/core/log"
	"github.com/tessellated-io/fractal/core/nettrack"
	"github.com/tessellated-io/fractal/core/runner"
)

// Runs an http server that serves exactly the handler it is given. Nothing is registered on, or served from, http.DefaultServeMux.
// On shutdown, Cleanup drains in-flight requests via http.Server.Shutdown before canceling any that remain.
//
// The server binds in Start, on a listener from the nettrack.ConnFactory the task was built with, and Shutdown closes that listener. The
// factory is what instruments every connection the server accepts.
//
// The task is single-use: an http.Server cannot serve again after Shutdown, so a second Start returns ErrAlreadyStarted.
type Http struct {
	name string

	server      *http.Server
	connFactory *nettrack.ConnFactory

	// Set by the first Start; a later Start is refused
	started atomic.Bool

	// Canceled by Cleanup once Shutdown has returned, whether the drain completed or gave up. Request contexts are canceled with it (see
	// Start), so a handler still running after the drain does not outlive the task. It lives on the struct rather than in Start so that
	// Cleanup can always cancel it, even if Cleanup runs before Start has executed.
	stopped     context.Context
	markStopped context.CancelFunc

	logger *log.Logger
}

var _ runner.Task = (*Http)(nil)

// The timeouts the task has always used. Use these unless there is a specific reason not to: they encode operational lessons.
const (
	// Set read/write timeouts to be generously long. This prevents resource exhaustion while also giving clients the ability to be slow.
	//
	// NOTE: This could break for a long upload, if this task is ever used in that context. Revisit if this ever becomes true.
	DefaultHttpReadTimeout  = 30 * time.Second
	DefaultHttpWriteTimeout = 30 * time.Second

	// Configure how long to keep a connection open with keep-alive for. We use 120s because it's comfortably longer than the default idle
	// timeout of common clients and LBs (Go's http.Transport is 90s, ALBs 60s, nginx 75s), so with default-configured clients the client
	// always closes first and we don't reap connections a client was trying to re-use. A client tuned to idle longer than 120s could still
	// hit the race, but that's the standard keep-alive tradeoff.
	//
	// This specific bug burned us when syncing an op-node, where connections were defaulting to getting torn down at 3s and the node was
	// polling at 3s, causing op-node to report EOF on post requests while prism showed no erroneous output.
	DefaultHttpIdleTimeout = 120 * time.Second
)

// Creates an http server task that serves handler on listenPort, on a listener from connFactory, with the default timeouts. See
// NewHttpWithTimeouts.
func NewHttp(
	name string,
	listenPort uint16,
	handler http.Handler,
	connFactory *nettrack.ConnFactory,
	logger *log.Logger,
) (*Http, error) {
	return NewHttpWithTimeouts(name, listenPort, handler, connFactory, DefaultHttpReadTimeout, DefaultHttpWriteTimeout, DefaultHttpIdleTimeout, logger)
}

// Creates an http server task that serves handler on listenPort, on a listener from connFactory, with the given timeouts.
//
// The handler is required: a nil handler would make net/http fall back to http.DefaultServeMux, which serves whatever any package in
// the process has registered globally.
//
// The connection factory is required too, and it is the only way the task binds: it is meant to be the metrics connection factory, so
// that the bytes of every connection the server accepts are counted. The task takes it by its concrete type, which is why the factory
// lives in core/nettrack rather than core/metrics.
//
// readTimeout bounds reading an entire request, headers and body. writeTimeout bounds writing the response, measured from the end of
// reading the request headers, so it includes the time the handler takes: a handler that runs longer than it has its response cut off
// with no error surfaced to it, and the client sees a closed connection. idleTimeout is how long an idle keep-alive connection is held
// open waiting for its next request. Each must be positive, since net/http treats zero as no timeout at all.
func NewHttpWithTimeouts(
	name string,
	listenPort uint16,
	handler http.Handler,
	connFactory *nettrack.ConnFactory,
	readTimeout time.Duration,
	writeTimeout time.Duration,
	idleTimeout time.Duration,
	logger *log.Logger,
) (*Http, error) {
	if handler == nil {
		return nil, errors.New("handler must not be nil")
	}
	if connFactory == nil {
		return nil, errors.New("connection factory must not be nil")
	}
	if readTimeout <= 0 {
		return nil, errors.New("read timeout must be positive")
	}
	if writeTimeout <= 0 {
		return nil, errors.New("write timeout must be positive")
	}
	if idleTimeout <= 0 {
		return nil, errors.New("idle timeout must be positive")
	}

	// Signals that the server has been shut down, see the comment on Http.stopped
	stopped, markStopped := context.WithCancel(context.Background())

	// Create an http server
	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", listenPort),
		Handler: handler,

		// See NewHttpWithTimeouts for what each bounds
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		IdleTimeout:  idleTimeout,
	}

	h := &Http{
		name:        name,
		server:      server,
		connFactory: connFactory,
		stopped:     stopped,
		markStopped: markStopped,
		logger:      logger.With("http_server_runnable", name, "port", listenPort),
	}

	return h, nil
}

func (h *Http) Name() string {
	return h.name
}

func (h *Http) Start(ctx context.Context) error {
	// An http.Server cannot serve again once Shutdown has been called on it, so refuse a second run up front
	if !h.started.CompareAndSwap(false, true) {
		return fmt.Errorf("http server %s: %w", h.name, ErrAlreadyStarted)
	}

	h.logger.Info("got request to start http server")

	// Build the context every request derives from. Requests inherit the values of the Start context (whatever the caller put on it)
	// but deliberately NOT its cancellation: the runner cancels the Start context before it calls Cleanup, so if requests hung off it
	// they would all be aborted before Shutdown had a chance to drain them. Requests are instead canceled with h.stopped, which Cleanup
	// cancels once Shutdown has returned.
	//
	// NOTE: cancelRequests is intentionally not deferred. The request context must outlive Start, which returns as soon as ctx is
	// canceled while the server is still draining. It is released when h.stopped is canceled.
	requestCtx, cancelRequests := context.WithCancel(context.WithoutCancel(ctx))
	context.AfterFunc(h.stopped, cancelRequests)
	h.server.BaseContext = func(l net.Listener) context.Context {
		return requestCtx
	}

	// Channel to plumb back errors
	errCh := make(chan error, 1)

	// Asynchronously run the server
	go func() {
		// Bind on a listener from the factory, then serve. This is what ListenAndServe does, with the listener coming from the factory
		// instead. Serve takes ownership of the listener: Shutdown closes it, and a server that has already been shut down refuses it,
		// closes it and returns ErrServerClosed, as ListenAndServe would.
		listener, err := h.connFactory.Listen("tcp", h.server.Addr)
		if err != nil {
			errCh <- fmt.Errorf("unable to listen for http server %s on %s: %w", h.name, h.server.Addr, err)
			return
		}

		errCh <- h.server.Serve(listener)
	}()
	h.logger.Info("started http server")

	// Listen for either an error from the server (returns err unless shutdown stop are called, and that won't happen till cleanup) or
	// when running context is canceled.
	select {
	case <-ctx.Done():
		h.logger.Info("server got shutdown signal from context", "err", ctx.Err())
		return ctx.Err()
	case err := <-errCh:
		// We should only get nil if graceful stop is called, and graceful stop should always be called after this terminates
		if err == http.ErrServerClosed {
			h.logger.Warn("http server runnable got an http.errserverclosed error, which should not happen", "error", err)
		} else {
			h.logger.Error("http server terminated with error", "err", err)
		}

		return err
	}
}

func (h *Http) Cleanup(ctx context.Context) error {
	// Shutdown stops accepting new connections and waits, up to ctx, for in-flight requests to finish. Request contexts stay live
	// during this drain, see the comment on Http.stopped.
	h.logger.Info("gracefully stopping http server")
	err := h.server.Shutdown(ctx)
	switch {
	case err == nil:
		h.logger.Info("http server successfully stopped")
	case corecontext.IsContextError(err):
		// Shutdown returns ctx's error when ctx ends before the drain is done. That is a failed drain, with requests about to be cut
		// off, and it is reported as such rather than as a context error: a runner that is itself stopping treats a context error from
		// its task as a clean exit, so the plain ctx error would let an enclosing runner report a cut-off drain as a clean shutdown.
		h.logger.Error("http server did not drain before its cleanup context ended", "error", err)
		err = fmt.Errorf("http server %s did not drain before its cleanup context ended: %v", h.name, err)
	default:
		h.logger.Error("error shutting down http server", "error", err)
	}

	// Whether the drain completed or gave up, cancel any request that is still running so a stuck handler does not outlive the task.
	h.markStopped()

	return err
}
