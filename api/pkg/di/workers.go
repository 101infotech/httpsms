package di

import (
	"context"
	"fmt"
	"time"

	"github.com/NdoleStudio/stacktrace"
)

// backgroundWorkerInterval is how often the background worker looks for due bulk batches and lost notifications
const backgroundWorkerInterval = 10 * time.Second

// bulkReleaseLimit caps how many bulk messages one sweep releases. A backlog (for example after
// downtime) then drains at 900 a minute instead of hitting the API with thousands of events at once.
// That is still far more than the phones can send (15 a minute each).
const bulkReleaseLimit = 150

// notificationRecoveryLimit caps how many lost phone notifications one sweep re-sends
const notificationRecoveryLimit = 200

// StartBackgroundWorkers runs the database-backed jobs that must survive a restart:
// releasing bulk SMS batches when they are due, re-sending phone notifications lost by a restart,
// and running expiry checks lost by a restart.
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

		if _, err := messageService.DispatchDueBatches(ctx, bulkReleaseLimit); err != nil {
			logger.Error(stacktrace.Propagatef(err, "cannot release due bulk batches"))
		}

		if _, err := notificationService.RecoverStaleNotifications(ctx, notificationRecoveryLimit); err != nil {
			logger.Error(stacktrace.Propagatef(err, "cannot recover stale phone notifications"))
		}

		if _, err := messageService.RecoverLostExpiryChecks(ctx, notificationRecoveryLimit); err != nil {
			logger.Error(stacktrace.Propagatef(err, "cannot recover lost expiry checks"))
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
