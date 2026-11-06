package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"read_track/internal/bot"
	"read_track/internal/telegram"
)

type fakeSource struct {
	updates []telegram.Update
	calls   int
}

func (f *fakeSource) GetUpdates(ctx context.Context, offset int64) ([]telegram.Update, error) {
	f.calls++
	if f.calls > 1 {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.updates, nil
}

type fakeHandler struct {
	cancel context.CancelFunc
	texts  []string
	users  []int64
}

func (f *fakeHandler) Handle(ctx context.Context, msg bot.Message) error {
	f.texts = append(f.texts, msg.Text)
	f.users = append(f.users, msg.UserID)
	f.cancel()
	return nil
}

type fakeLogs struct {
	ids       []int64
	messages  []string
	err       error
	beforeLen int
	handler   *fakeHandler
}

func (f *fakeLogs) Write(ctx context.Context, telegramID int64, message string) error {
	f.ids = append(f.ids, telegramID)
	f.messages = append(f.messages, message)
	if f.handler != nil {
		f.beforeLen = len(f.handler.texts)
	}
	return f.err
}

func TestPollWritesLogBeforeHandle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	handler := &fakeHandler{cancel: cancel}
	logs := &fakeLogs{handler: handler}
	source := &fakeSource{updates: []telegram.Update{{
		UpdateID: 4,
		Message: &telegram.Message{
			Text: "/start",
			From: &telegram.User{ID: 77},
			Chat: telegram.Chat{ID: 77},
		},
	}}}

	New(source, handler, logs, slog.Default()).Run(ctx)

	if len(logs.ids) != 1 || logs.ids[0] != 77 || logs.messages[0] != "/start" {
		t.Fatalf("logs = ids %v messages %v", logs.ids, logs.messages)
	}
	if logs.beforeLen != 0 {
		t.Fatalf("log written after handle, handled=%d", logs.beforeLen)
	}
	if len(handler.users) != 1 || handler.users[0] != 77 {
		t.Fatalf("handled users = %v", handler.users)
	}
}

func TestLogErrorStillHandlesMessage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	handler := &fakeHandler{cancel: cancel}
	logs := &fakeLogs{err: errors.New("db down"), handler: handler}
	source := &fakeSource{updates: []telegram.Update{{
		UpdateID: 1,
		Message: &telegram.Message{
			Text: "hello",
			From: &telegram.User{ID: 5},
			Chat: telegram.Chat{ID: 5},
		},
	}}}

	New(source, handler, logs, slog.New(slog.DiscardHandler)).Run(ctx)

	if len(handler.texts) != 1 || handler.texts[0] != "hello" {
		t.Fatalf("handled = %v", handler.texts)
	}
}
