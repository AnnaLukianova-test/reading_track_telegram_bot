package worker

import (
	"context"
	"encoding/json"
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
			w.log.Error("Context error: " + ctx.Err().Error())
			return
		}
		updates, err := w.source.GetUpdates(ctx, offset)

		if err != nil {
			if ctx.Err() != nil {
				w.log.Error("Context error: " + ctx.Err().Error())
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

			var msg bot.Message
			var ok bool

			if update.IsMessage() {
				msg, ok = textMessage(update)
				if !ok {
					x, _ := json.Marshal(update)

					w.log.Error(string(x))
					w.log.Error("Could not extract message from update")
					continue
				}
			} else {
				msg, ok = callbackMessage(update)
				if !ok {
					w.log.Error("Could not extract callback from update")
					continue
				}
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

func callbackMessage(update telegram.Update) (bot.Message, bool) {
	if update.CallbackQuery == nil || update.CallbackQuery.From == nil {
		return bot.Message{}, false
	}
	if strings.TrimSpace(update.CallbackQuery.Data) == "" {
		return bot.Message{}, false
	}
	from := update.CallbackQuery.From
	return bot.Message{
		ChatID:    update.CallbackQuery.Mess.Chat.ID,
		UserID:    from.ID,
		FirstName: from.FirstName,
		LastName:  from.LastName,
		Username:  from.Username,
		Text:      update.CallbackQuery.Data,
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
