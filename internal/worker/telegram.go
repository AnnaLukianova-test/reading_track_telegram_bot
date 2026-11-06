package worker

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"read_track/internal/bot"
	"read_track/internal/telegram"
)

type UpdateSource interface {
	GetUpdates(ctx context.Context, offset int64) ([]telegram.Update, error)
}

type Handler interface {
	Handle(ctx context.Context, msg bot.Message) error
}

type MessageLog interface {
	Write(ctx context.Context, telegramID int64, message string) error
}

type Worker struct {
	source  UpdateSource
	handler Handler
	logs    MessageLog
	log     *slog.Logger
}

func New(source UpdateSource, handler Handler, logs MessageLog, log *slog.Logger) *Worker {
	return &Worker{source: source, handler: handler, logs: logs, log: log}
}

func (w *Worker) Run(ctx context.Context) {
	var offset int64
	for {
		if ctx.Err() != nil {
			return
		}
		updates, err := w.source.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			w.log.Error("telegram poll", "err", err)
			if !wait(ctx, time.Second) {
				return
			}
			continue
		}
		for _, update := range updates {
			if update.UpdateID+1 > offset {
				offset = update.UpdateID + 1
			}
			msg, ok := textMessage(update)
			if !ok {
				continue
			}
			if err := w.logs.Write(ctx, msg.UserID, msg.Text); err != nil && ctx.Err() == nil {
				w.log.Error("write telegram log", "err", err)
			}
			if err := w.handler.Handle(ctx, msg); err != nil && ctx.Err() == nil {
				w.log.Error("handle telegram update", "err", err)
			}
		}
	}
}

func textMessage(update telegram.Update) (bot.Message, bool) {
	if update.Message == nil || update.Message.From == nil {
		return bot.Message{}, false
	}
	if strings.TrimSpace(update.Message.Text) == "" {
		return bot.Message{}, false
	}
	from := update.Message.From
	return bot.Message{
		ChatID:    update.Message.Chat.ID,
		UserID:    from.ID,
		FirstName: from.FirstName,
		LastName:  from.LastName,
		Username:  from.Username,
		Text:      update.Message.Text,
	}, true
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
