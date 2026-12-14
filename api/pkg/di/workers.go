package di

import (
	"context"
	"fmt"
	"time"

	"github.com/NdoleStudio/stacktrace"
)

// backgroundWorkerInterval is how often the background worker looks for due bulk batches and lost notifications
const backgroundWorkerInterval = 10 * time.Second

// backgroundWorkerBatchLimit caps how many rows one sweep handles, so a single sweep stays short
const backgroundWorkerBatchLimit = 500

// StartBackgroundWorkers runs the database-backed jobs that must survive a restart:
// releasing bulk SMS batches when they are due, and re-sending phone notifications lost by a restart.
func (container *Container) StartBackgroundWorkers() {
	messageService := container.MessageService()
	notificationService := container.NotificationService()
	logger := container.Logger()

	sweep := func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Error(stacktrace.NewErrorf("background worker panic: %v", r))
			}
		}()

		ctx, cancel := context.WithTimeout(context.Background(), backgroundWorkerInterval*3)
		defer cancel()

		if _, err := messageService.DispatchDueBatches(ctx, backgroundWorkerBatchLimit); err != nil {
			logger.Error(stacktrace.Propagatef(err, "cannot release due bulk batches"))
		}

		if _, err := notificationService.RecoverStaleNotifications(ctx, backgroundWorkerBatchLimit); err != nil {
			logger.Error(stacktrace.Propagatef(err, "cannot recover stale phone notifications"))
		}
	}

	go func() {
		logger.Info(fmt.Sprintf("background worker started, sweeping every [%s]", backgroundWorkerInterval))
		ticker := time.NewTicker(backgroundWorkerInterval)
		defer ticker.Stop()
		for range ticker.C {
			sweep()
		}
	}()
}
