package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// The signals that ask every running runner to shut down
var shutdownSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM}

// Cause of a runner context canceled by a shutdown signal, see context.Cause
var errShutdownSignal = errors.New("shutdown signal received")

// Indirections over os/signal so tests can drive the root without sending real signals to the test process
var (
	notifySignals = signal.Notify
	stopSignals   = signal.Stop
)

// One process-wide listener for shutdown signals, shared by every runner that is running. The first Run in the process arms it and
// the last Run to return disarms it, so nested and sibling runners never register listeners of their own.
//
// On the first signal it stops listening and then cancels every context derived from it. Stopping first means a second signal that
// arrives while runners are still cleaning up falls through to Go's default disposition and terminates the process, rather than being
// swallowed: first signal graceful, second signal immediate. That holds when nothing else in the process has registered its own
// listener for these signals; if something has, the second signal is delivered there instead.
type signalRoot struct {
	mu sync.Mutex

	// Number of runners currently derived from the root. The listener is armed while this is positive.
	refs int

	// Canceled on the first signal, or when the root is disarmed. Nil while disarmed.
	ctx context.Context

	// Unregisters the listener and cancels ctx. Nil while disarmed.
	stop func()
}

// The root every runner derives from
var sharedSignalRoot = &signalRoot{}

// Returns a context derived from parent that is also canceled by the first shutdown signal, and a release fn that must be called once
// the runner has returned. context.Cause of the returned context wraps errShutdownSignal when the signal caused the cancellation, and
// is the parent's cause when the parent did; for nested runners either can arrive first.
func (s *signalRoot) derive(parent context.Context) (context.Context, func()) {
	s.mu.Lock()
	if s.refs == 0 {
		s.arm()
	}
	s.refs++
	root := s.ctx
	s.mu.Unlock()

	ctx, cancel := context.WithCancelCause(parent)

	// Cancel the derived context when the root is, carrying the root's cause. A runner started after the first signal, for instance
	// by a cleanup fn draining in-flight work through a runner, is deliberately NOT linked: that signal has been consumed, and the
	// runner is bounded by its own parent exactly as it was when every runner had a listener of its own. A second signal terminates
	// the process.
	unlink := func() bool { return false }
	if root.Err() == nil {
		unlink = context.AfterFunc(root, func() {
			cancel(context.Cause(root))
		})
	}

	release := func() {
		unlink()
		cancel(nil)

		s.mu.Lock()
		defer s.mu.Unlock()
		s.refs--
		if s.refs == 0 {
			s.disarm()
		}
	}

	return ctx, release
}

// Registers the listener. Must be called with s.mu held and s.refs == 0.
func (s *signalRoot) arm() {
	ctx, cancel := context.WithCancelCause(context.Background())
	signals := make(chan os.Signal, 1)
	notifySignals(signals, shutdownSignals...)

	s.ctx = ctx
	s.stop = func() {
		stopSignals(signals)
		cancel(nil)
	}

	go func() {
		select {
		case received := <-signals:
			// Stop listening BEFORE canceling, so that a second signal during shutdown terminates the process instead of being ignored.
			// The cause also wraps context.Canceled, so a task that returns context.Cause(ctx) is still sanitized as a clean exit.
			stopSignals(signals)
			cancel(fmt.Errorf("%w: %w: %s", errShutdownSignal, context.Canceled, received))
		case <-ctx.Done():
			// Disarmed because the last runner returned
		}
	}()
}

// Unregisters the listener. Must be called with s.mu held and s.refs == 0.
func (s *signalRoot) disarm() {
	s.stop()
	s.ctx = nil
	s.stop = nil
}
