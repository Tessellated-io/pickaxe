package lazy_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/lazy"
)

func TestValueCachesZero(t *testing.T) {
	var value lazy.Value[int]
	var calls atomic.Int32
	fetch := func(context.Context) (int, error) {
		calls.Add(1)
		return 0, nil
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := value.Get(ctx, fetch)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, calls.Load())

	for _, caller := range []context.Context{t.Context(), ctx} {
		got, err := value.Get(caller, fetch)
		require.NoError(t, err)
		assert.Zero(t, got)
	}
	assert.EqualValues(t, 1, calls.Load())
}

func TestValueSharesFailureAndRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		value := lazy.NewValue[string]()
		failure := errors.New("fetch failed")
		release := make(chan struct{})
		var calls atomic.Int32
		fetch := func(context.Context) (string, error) {
			if calls.Add(1) == 1 {
				<-release
				return "partial", failure
			}
			return "cosmos", nil
		}

		for range 10 {
			go func() {
				got, err := value.Get(t.Context(), fetch)
				assert.ErrorIs(t, err, failure)
				assert.Empty(t, got)
			}()
		}
		synctest.Wait()
		assert.EqualValues(t, 1, calls.Load())
		close(release)
		synctest.Wait()

		for range 2 {
			got, err := value.Get(t.Context(), fetch)
			require.NoError(t, err)
			assert.Equal(t, "cosmos", got)
		}
		assert.EqualValues(t, 2, calls.Load())
	})
}

func TestValueFirstCallerTimesOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		value := lazy.NewValue[string]()
		var calls atomic.Int32
		release := make(chan struct{})
		fetch := func(ctx context.Context) (string, error) {
			calls.Add(1)
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-release:
				return "cosmos", nil
			}
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		first := make(chan error, 1)
		go func() {
			_, err := value.Get(ctx, fetch)
			first <- err
		}()
		synctest.Wait()

		for range 10 {
			go func() {
				got, err := value.Get(t.Context(), fetch)
				assert.NoError(t, err)
				assert.Equal(t, "cosmos", got)
			}()
		}
		synctest.Wait()
		// Virtual time advances to the first caller's deadline.
		assert.ErrorIs(t, <-first, context.DeadlineExceeded)
		close(release)
		synctest.Wait()
		assert.EqualValues(t, 1, calls.Load())
	})
}

func TestValueRetryDuringCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		value := lazy.NewValue[string]()
		var calls atomic.Int32
		canceled := make(chan struct{})
		release := make(chan struct{})
		fetch := func(ctx context.Context) (string, error) {
			if calls.Add(1) == 1 {
				<-ctx.Done()
				close(canceled)
				<-release
				return "", ctx.Err()
			}
			return "cosmos", nil
		}

		ctx, cancel := context.WithCancel(t.Context())
		first := make(chan error, 1)
		go func() {
			_, err := value.Get(ctx, fetch)
			first <- err
		}()
		synctest.Wait()
		cancel()
		// The caller can return even while fetch is still cleaning up.
		assert.ErrorIs(t, <-first, context.Canceled)
		<-canceled

		// Join after the last caller left but before the old fetch exits.
		go func() {
			got, err := value.Get(t.Context(), fetch)
			assert.NoError(t, err)
			assert.Equal(t, "cosmos", got)
		}()
		synctest.Wait()
		close(release)
		synctest.Wait()
		assert.EqualValues(t, 2, calls.Load())
	})
}
