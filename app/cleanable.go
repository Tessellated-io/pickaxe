package app

import (
	"context"
	"sync"
)

// Cleanable wrapper is a wrapper for a Cleanable that synchronizes calls to ensure Cleanup is only called once
type cleanableWrapper struct {
	delegate  Cleanable
	cleanedUp bool
	mu        *sync.Mutex
}

var _ Cleanable = (*cleanableWrapper)(nil)

func newCleanableWrapper(delegate Cleanable) Cleanable {
	c := &cleanableWrapper{
		delegate:  delegate,
		cleanedUp: false,
		mu:        &sync.Mutex{},
	}
	return c
}

// Cleanable

func (c *cleanableWrapper) Cleanup(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cleanedUp {
		return nil
	}

	err := c.delegate.Cleanup(ctx)
	c.cleanedUp = true

	return err
}
