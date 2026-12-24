package app

import (
	"context"
	"sync"
)

// Cleanable wrapper is a wrapper for a Cleanable that synchronizes calls to ensure Cleanup is only called once
type cleanableWrapper struct {
	delegate Cleanable

	mu         *sync.Mutex
	cleanedUp  bool
	cleanupErr error
}

var _ Cleanable = (*cleanableWrapper)(nil)

func newCleanableWrapper(delegate Cleanable) Cleanable {
	c := &cleanableWrapper{
		delegate:   delegate,
		mu:         &sync.Mutex{},
		cleanedUp:  false,
		cleanupErr: nil,
	}
	return c
}

// Cleanable

func (c *cleanableWrapper) Cleanup(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cleanedUp {
		return c.cleanupErr
	}

	err := c.delegate.Cleanup(ctx)
	c.cleanedUp = true
	c.cleanupErr = err

	return err
}
