package filesystem

import (
	"context"
	"fmt"

	"golang.org/x/sync/singleflight"
)

// sharedCheck runs a check that can't be canceled, such as one that waits for the filesystem, for callers that
// can't wait for it forever. At most one run is in progress: the callers that come during it share its result, so
// that a hanging check blocks one goroutine, however many callers there are.
type sharedCheck struct {
	run   func() error
	group singleflight.Group
}

// do returns the result of the run in progress, or of a new one, or an error that wraps that of ctx once ctx ends,
// which leaves the run going.
func (c *sharedCheck) do(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("check storage directory: %w", err)
	}

	result := c.group.DoChan("", func() (any, error) { return nil, c.run() })
	select {
	case r := <-result:
		return r.Err
	case <-ctx.Done():
		return fmt.Errorf("check storage directory: %w", ctx.Err())
	}
}
