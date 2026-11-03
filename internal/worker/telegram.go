package worker

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"read_track/internal/telegram"
)

type Worker struct {
	client telegram.Client
	log    *slog.Logger
}

func New(client telegram.Client, log *slog.Logger) *Worker {
	return &Worker{client: client, log: log}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var running atomic.Bool
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !running.CompareAndSwap(false, true) {
				w.log.Info("skip telegram poll; previous tick still running")
				continue
			}
			go func() {
				defer running.Store(false)
				if err := w.client.Poll(ctx); err != nil && ctx.Err() == nil {
					w.log.Error("telegram poll", "err", err)
				}
			}()
		}
	}
}
