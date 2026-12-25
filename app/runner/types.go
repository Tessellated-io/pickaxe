package runner

import "context"

// The fns a runner drives when built with NewRunner. They follow the same contract as Task.Start and Task.Cleanup.
type (
	RunnerRunFn     = func(ctx context.Context) error
	RunnerCleanupFn = func(ctx context.Context) error
)

type Runner interface {
	Name() string
	Run(ctx context.Context) error
}

// A unit of work driven by a Runner. The README describes the lifecycle in full; the short version:
//
// Start runs the work until it is done or ctx is canceled, and must return promptly once ctx is canceled.
//
// Cleanup releases the task's resources. It is called exactly once, either after Start returned on its own, or as soon as the runner
// is asked to stop. In that second case it runs concurrently with Start, and can even run before Start has executed at all, so neither
// may depend on the other having finished. Cleanup gets its own context bounded by the runner's cleanup timeout and must return when
// it expires.
//
// A Task instance is used for one Run. Build a new one for each run.
type Task interface {
	Name() string

	// NOTE: Do not use `Run`, otherwise you can pass tasks to Runner APIs and vice versa, which gets pretty confusing.
	Start(ctx context.Context) error
	Cleanup(ctx context.Context) error
}
