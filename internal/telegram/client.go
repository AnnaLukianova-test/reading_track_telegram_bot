package telegram

import (
	"context"
	"log/slog"
)

type Client interface {
	Poll(ctx context.Context) error
}

type StubClient struct {
	token string
	log   *slog.Logger
}

func NewStubClient(token string, log *slog.Logger) *StubClient {
	return &StubClient{token: token, log: log}
}

func (c *StubClient) Poll(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.log.Info("telegram poll stub", "token_set", c.token != "")
	return nil
}
