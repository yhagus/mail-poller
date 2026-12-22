package service

import (
	"context"
	"time"

	"github.com/yhagus/mail-poller/internal/store"
)

const (
	activityRetention       = 7 * 24 * time.Hour
	activityCleanupInterval = time.Hour
)

func deleteOldActivity(ctx context.Context, dataStore *store.Store, now time.Time) error {
	return dataStore.DeleteActivityBefore(ctx, now.Add(-activityRetention))
}

// keepDeletingOldActivity deletes the Activity log entries that have become too old
// at every interval, until ctx ends. After a failure it tries again the next time.
func keepDeletingOldActivity(ctx context.Context, dataStore *store.Store, opts Options) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-opts.After(activityCleanupInterval):
		}
		if err := deleteOldActivity(ctx, dataStore, opts.Now()); err != nil && ctx.Err() == nil {
			opts.Logger.ErrorContext(ctx, "old Activity log entries not deleted", "error", err)
		}
	}
}
