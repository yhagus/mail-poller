// Package clock sets time limits on the service's own clock, which tests control.
package clock

import (
	"context"
	"time"
)

// WithTimeout is context.WithTimeout on the clock behind after, which works as
// time.After does. The context it returns has no deadline and always ends with
// context.Canceled. The caller must call the CancelFunc.
func WithTimeout(ctx context.Context, limit time.Duration, after func(time.Duration) <-chan time.Time) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	expired := after(limit)
	go func() {
		select {
		case <-expired:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}
