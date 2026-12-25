package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/tessellated-io/pickaxe/log"
)

// Watchdog that enforces only one application can be made
var watchdog atomic.Bool

type app struct {
	mu        *sync.Mutex
	tasks     []Task
	resources []Resource

	started bool

	logger *log.Logger
}

var _ App = (*app)(nil)

func NewApp(logger *log.Logger) (App, error) {
	if watchdog.Swap(true) {
		return nil, errors.New("cannot initialize multiple apps")
	}

	a := &app{
		mu:        &sync.Mutex{},
		tasks:     []Task{},
		resources: []Resource{},

		started: false,

		logger: logger.With("module", "app"),
	}
	return a, nil
}

// App

func (a *app) AddResource(r Resource) error {
	if r == nil {
		return errors.New("cannot add nil resource to app")
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.started {
		return fmt.Errorf("cannot add resource %s to running app", r.Name())
	}

	a.warnForDuplicateNames(r.Name())

	a.resources = append(a.resources, r)
	return nil
}

func (a *app) AddTask(t Task) error {
	if t == nil {
		return errors.New("cannot add nil task to app")
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if a.started {
		return fmt.Errorf("cannot add task %s to running app", t.Name())
	}

	a.warnForDuplicateNames(t.Name())

	a.tasks = append(a.tasks, t)
	return nil
}

func (a *app) Run(ctx context.Context) error {
	// Set app as started. This prevents any other tasks/resources from being added to the app, making them immutable.
	err := a.setRunning()
	if err != nil {
		return err
	}

	panic("unimplemented")
}

func (a *app) Cleanup(ctx context.Context) error {
	panic("unimplemented")
}

// Helpers

func (a *app) setRunning() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.started {
		return errors.New("cannot call run multiple times on an app")
	}

	a.started = true
	return nil
}

func (a *app) warnForDuplicateNames(name string) {
	found := false
	for _, t := range a.tasks {
		if t.Name() == name {
			found = true
		}
	}
	for _, r := range a.resources {
		if r.Name() == name {
			found = true
		}
	}

	if found {
		a.logger.Warn(
			"multiple components registered with the same name",
			"name", name,
		)
	}
}
