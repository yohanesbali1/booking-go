package worker

import (
	"context"
	"log/slog"
	"time"

	"antrian-api/internal/queue"
)

type Worker struct {
	Room               *queue.WaitingRoom
	Logger             *slog.Logger
	PromoteInterval    time.Duration
	CartExpiryInterval time.Duration
}

func New(room *queue.WaitingRoom, logger *slog.Logger, promoteInterval, cartExpiryInterval time.Duration) *Worker {
	if promoteInterval <= 0 {
		promoteInterval = 2 * time.Second
	}
	if cartExpiryInterval <= 0 {
		cartExpiryInterval = 5 * time.Second
	}
	return &Worker{Room: room, Logger: logger, PromoteInterval: promoteInterval, CartExpiryInterval: cartExpiryInterval}
}

func (w *Worker) Start(ctx context.Context) {
	go w.loop(ctx, "promoter", w.PromoteInterval, func(c context.Context) {
		released, err := w.Room.ReleaseExpiredLeases(c)
		if err != nil {
			w.Logger.ErrorContext(c, "release expired leases failed", "error", err)
			return
		}
		promoted, err := w.Room.Promote(c)
		if err != nil {
			w.Logger.ErrorContext(c, "promote failed", "error", err)
			return
		}
		if released > 0 || promoted > 0 {
			w.Logger.InfoContext(c, "waiting room sweep", "released", released, "promoted", promoted)
		}
	})
	go w.loop(ctx, "cart_expiry", w.CartExpiryInterval, func(c context.Context) {
		expired, err := w.Room.ExpireCarts(c)
		if err != nil {
			w.Logger.ErrorContext(c, "cart expiry failed", "error", err)
			return
		}
		if expired > 0 {
			w.Logger.InfoContext(c, "carts expired", "count", expired)
		}
	})
}

func (w *Worker) loop(ctx context.Context, name string, interval time.Duration, fn func(context.Context)) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			w.Logger.Info("worker stopped", "name", name)
			return
		case <-ticker.C:
			fn(ctx)
		}
	}
}
