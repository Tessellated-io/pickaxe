package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/bytedance/gopkg/util/logger"
	"github.com/tessellated-io/pickaxe/log"
)

var watchdog = atomic.Bool{}

type app struct {
	componentsMu *sync.Mutex
	tasks        []Task
	resources    []Resource

	startedMu *sync.RWMutex
	started   bool

	logger *log.Logger
}

var _ App = (*app)(nil)

func NewApp(logger *log.Logger) (App, error) {
	alreadyInitialized := watchdog.Swap(true)
	if alreadyInitialized {
		return nil, errors.New("attempted to initialize more than one app, this is not a supported configuration")
	}

	a := &app{
		componentsMu: &sync.Mutex{},
		tasks:        []Task{},
		resources:    []Resource{},

		startedMu: &sync.RWMutex{},
		started:   false,

		logger: logger.With("module", "app"),
	}
	return a, nil
}

// App

func (a *app) AddResource(r Resource) error {
	if r == nil {
		return errors.New("cannot add nil resource to app")
	}

	if a.isStarted() {
		return fmt.Errorf("cannot add resource %s to running app", r.Name())
	}

	a.componentsMu.Lock()
	defer a.componentsMu.Unlock()

	a.warnForDuplicateNames(r.Name())

	a.resources = append(a.resources, r)
	return nil
}

func (a *app) AddTask(t Task) error {
	if t == nil {
		return errors.New("cannot add nil task to app")
	}

	if a.isStarted() {
		return fmt.Errorf("cannot add task %s to running app", t.Name())
	}

	a.componentsMu.Lock()
	defer a.componentsMu.Unlock()

	a.warnForDuplicateNames(t.Name())

	a.tasks = append(a.tasks, t)
	return nil
}

func (a *app) Run(ctx context.Context) error {
	// Set app as started. This prevents any other tasks/resources from being added to the app, making them immutable.
	a.setRunning()

	panic("unimplemented")
}

func (a *app) Cleanup(ctx context.Context) error {
	panic("unimplemented")
}

// Helpers

func (a *app) isStarted() bool {
	a.startedMu.RLock()
	defer a.startedMu.RUnlock()

	return a.started
}

func (a *app) setRunning() {
	a.startedMu.Lock()
	defer a.startedMu.Unlock()

	a.started = true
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
		logger.Warn(
			"attempted to add a duplicate resource / task name. adding tasks and resoureces multiple times to the same app is not a supported configuration",
			"name", name,
		)
	}
}
