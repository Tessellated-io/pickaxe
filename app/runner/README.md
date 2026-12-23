# Runner Framework

### You should always write new tasks, creating more runners is muddying the API surface

Runner framework is made of `Runner`s and `Task`s.  

## `Task`s

`Task`s are an item of work (Ex. run an http server). They have a `Start` and `Cleanup` fn. These are called by a `Runner`, **you should never call
cleanup directly**.

### Lifecycle

A `Runner` drives a `Task` like this:

1. `Start(ctx)` is called on its own goroutine. It runs until the work is done or `ctx` is canceled.
2. `Cleanup(ctx)` is called exactly once: either after `Start` returned on its own, or as soon as the runner is asked to stop (caller cancellation,
   deadline, or a shutdown signal). In that second case the runner cancels `Start`'s context and calls `Cleanup` **immediately, without waiting for
   `Start` to return**. `Start` and `Cleanup` therefore run concurrently during a shutdown, and `Cleanup` can even run before `Start` has executed a
   single line. Write both so that either ordering is fine: `Cleanup` must not depend on `Start` having finished, and `Start` must cope with its
   resources being torn down under it. The http task, for instance, returns as soon as its context is canceled and leaves draining the server to
   `Cleanup`.
3. `Cleanup` gets a fresh context bounded by the runner's cleanup timeout. It is not derived from `Start`'s canceled context, so cleanup work can still
   make progress, but **`Cleanup` must respect that context** and return when it expires. A `Cleanup` that has not returned by then is abandoned and
   reported as `runner.ErrCleanupTimedOut`.
4. After `Cleanup` returns, the runner waits for `Start` to return for whatever remains of the cleanup timeout; the timeout bounds cleanup and that
   wait together. A `Start` that has not returned by then is abandoned and reported as `runner.ErrTaskDidNotStop`.

A `Task` instance is used for one `Run`; build a new one for each run. The standard server tasks enforce this: an `http.Server` cannot serve again after
`Shutdown` and a `grpc.Server` cannot after `Stop`, so a second `Start` on `Http` or `Grpc` returns `task.ErrAlreadyStarted` instead of failing obscurely
inside the server. A task you write may be re-runnable if its `Start` and `Cleanup` allow it (a `Timed` wrapping such a task can be run repeatedly); if it
wraps something that cannot be restarted, guard against reuse the same way.

### Contexts

The context passed to `Start` is derived from the context the `Runner` was run with: values and deadlines set by the caller are visible to the task, and
the context is canceled as soon as the runner is asked to stop (caller cancellation, deadline, or a shutdown signal).

**`Start` must respect context cancellation**, otherwise `Runner` will report errors that the task hung. You can freely return `Context` errors, and `Runner`
will sanitize them.

**NOTE**: If you use subrunners (see code examples) you get a lot of this for free.

> `Runner` is smart about sanitizing context errors. Once the runner has been asked to stop, a `context.Canceled` or `context.DeadlineExceeded` returned by
the task is treated as a clean exit. While the runner is still running, the same errors are reported, so a timed-out http request inside a `Task` is not hidden.

That sanitizing is also why a failure during shutdown must not look like a context error. A task's `Start` frequently runs a sub-runner, and once the
enclosing runner has been asked to stop, anything the sub-runner returns that wraps a context error is taken for a clean exit. So a cleanup that runs out
of time is reported as `runner.ErrCleanupTimedOut` rather than `context.DeadlineExceeded`, and the http and grpc tasks report a drain that was cut off with
a plain error rather than their context's. Do the same in a `Cleanup` of your own: **if it gives up because its context ended, return an error that does
not wrap the context error**, or an enclosing runner will report the failure as a clean shutdown.

### Errors

**Tasks are expected to sanitize their errors**, otherwise `Runner` will report the error. For instance, http server tasks should ignore `ErrServerClosed` errors from `ListenAndServe` (which is returned when `Shutdown` is called).

### Defaults and Wrappers

It's useful to think of tasks as wrappers (ex. a timed task can create a runner for task with a context cancellation). Some standard tasks (ex. run a grpc server)
are also provided.

The http and grpc tasks serve on a listener from the `nettrack.ConnFactory` they are built with, and take it by its concrete type: there is
no other way to bind one. The factory is the metrics connection factory, which `core/metrics` reaches as `MetricsTrackingConnFactory`, so
every connection a server accepts counts its bytes. Serving without instrumentation means building a factory on a tracker that discards
its reports, a choice written down where it is made. The grpc task takes a server the caller has built, so the per-RPC metrics, which are
interceptors and a stats handler on that server, remain the caller's to install.

### Synchronously and Sub `Runner`

**`Task`s should run synchronously** and only return when done. 

**Whenever you start a task, you should use a runner**. Otherwise you will have to remember to call cleanup etc.

Serial tasks:
```go
Start(ctx context.Context) error {
  task1 := ...
  runner1, err := runner.NewRunnerWithTask(task1, cleanupTimeout, logger)
  if err != nil {
    return err
  }

  // No need to bother with context cancellation, the runner will catch it and end the task here
  if err := runner1.Run(ctx); err != nil {
    return err
  }

  task2 := ...
  runner2, err := runner.NewRunnerWithTask(task2, cleanupTimeout, logger)
  if err != nil {
    return err
  }
  if err := runner2.Run(ctx); err != nil {
    return err
  }

  ...
}
```

Parallel Tasks:
```go
Start(ctx context.Context) error {
  task1 := ...
  runner1, err := ...

  task2 := ...
  runner2, err := ...

  multiRunner := runner.NewMultiRunner("my-tasks", []runner.Runner{runner1, runner2}, logger)

  // As above, runner will handle context cancellation
  return multiRunner.Run(ctx)
}
```

Recurring Tasks
```go
Start(ctx context.Context) error {
  for {
    // A runner reports its task's cancellation as nil, so the loop has to check the context itself, or it spins forever on shutdown
    if ctx.Err() != nil {
      return ctx.Err()
    }

    task := ...
    taskRunner, err := runner.NewRunnerWithTask(task, cleanupTimeout, logger)
    if err != nil {
      return err
    }

    // An error from the task breaks us out of the loop
    if err := taskRunner.Run(ctx); err != nil {
      return err
    }
  }
}
```

## `Runner`s

**Try not to think too much about `Runner`s**

Runners have one method, `Run`. This should run **synchronously** and blocks until the runner is done. 

There is `Runner` for a single task, and `MultiRunner` for many tasks. `MultiRunner` will cancel all tasks when the first task complete.

Runners run until their context is cancelled, or a signal is sent, or the underlying task(s) error. A `Runner` returns a single error: the `Start` error
if there is one, the `Cleanup` error otherwise, and when both fail one error that wraps both, so `errors.Is` matches either. A `MultiRunner` returns one
error that wraps every failed task's error, each named by its task, so `errors.Is` and `errors.As` see through it to a task's sentinel or to
`runner.ErrTaskDidNotStop` just as they would one level down.

### Signals

All runners in a process share one listener for `SIGINT` and `SIGTERM`, armed by the first `Run` and released by the last. The first signal asks every
running runner to shut down. A second signal terminates the process immediately (Go's default handling), so a cleanup that hangs can always be escaped
with a second Ctrl-C.

Two things to know about that:

- It holds when nothing else in the process listens for those signals. If your `main` wraps the runner in its own `signal.NotifyContext`, the second
  signal is delivered there instead and cleanup carries on. Supervisors that send `SIGTERM` then `SIGKILL` (Kubernetes, systemd) are unaffected; one
  that re-sends `SIGTERM` before cleanup finishes now gets an immediate exit rather than a completed drain.
- A runner started after the first signal, for instance a drain task run through a runner from a cleanup fn, is not canceled by that signal. It is
  bounded by its own context, as it always was.