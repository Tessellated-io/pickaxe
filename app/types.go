package app

import "context"

type App interface {
	Cleanable

	AddTask(t Task) error
	AddResource(r Resource) error

	Run(ctx context.Context) error
}

type Task interface {
	Name() string
	Start(ctx context.Context) error
}

type StoppableTask interface {
	Task

	Stop(ctx context.Context) error
}

type Cleanable interface {
	Cleanup(ctx context.Context) error
}

type CleanableTask interface {
	Task
	Cleanable
}

type Resource interface {
	Cleanable

	Name() string
}
