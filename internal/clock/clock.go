// Package clock sets time limits on the service's own clock, which tests control.
package clock

import (
	"context"
	"time"
)

// After waits on a clock, as time.After does on that of the system.
type After func(time.Duration) <-chan time.Time

// WithTimeout is context.WithTimeout on the clock behind after. The context it returns has no deadline and always ends with
// context.Canceled. The caller must call the CancelFunc.
func WithTimeout(ctx context.Context, limit time.Duration, after After) (context.Context, context.CancelFunc) {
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
