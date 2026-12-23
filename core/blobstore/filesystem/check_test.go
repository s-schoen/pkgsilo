package filesystem

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSharedCheck_ReturnsWhenContextEnds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		hang := make(chan struct{})
		c := sharedCheck{run: func() error { <-hang; return nil }}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		start := time.Now()

		err := c.do(ctx)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 2*time.Second, time.Since(start))
		close(hang)
	})
}

func TestSharedCheck_EndedContextStartsNoRun(t *testing.T) {
	t.Parallel()
	c := sharedCheck{run: func() error { t.Error("the check ran"); return nil }}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	assert.ErrorIs(t, c.do(ctx), context.Canceled)
}

func TestSharedCheck_SharesRunInProgress(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32
		errCheck := errors.New("read-only file system")
		hang := make(chan struct{})
		c := sharedCheck{run: func() error {
			runs.Add(1)
			<-hang
			return errCheck
		}}

		// A caller that gave up leaves its run to the later ones.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		require.ErrorIs(t, c.do(ctx), context.DeadlineExceeded)

		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() { assert.ErrorIs(t, c.do(t.Context()), errCheck) })
		}
		synctest.Wait()
		assert.Equal(t, int32(1), runs.Load())
		close(hang)
		wg.Wait()

		require.ErrorIs(t, c.do(t.Context()), errCheck)
		assert.Equal(t, int32(2), runs.Load(), "a finished run isn't reused")
	})
}
