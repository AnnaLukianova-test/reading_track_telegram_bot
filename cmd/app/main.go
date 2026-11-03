package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"read_track/internal/config"
	"read_track/internal/db"
	"read_track/internal/telegram"
	"read_track/internal/worker"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("connect database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("database connected")

	if err := db.Up(cfg.DatabaseURL); err != nil {
		log.Error("migrate database", "err", err)
		os.Exit(1)
	}
	log.Info("migrations applied")

	poller := telegram.NewStubClient(cfg.TelegramBotToken, log)
	log.Info("telegram worker started")
	worker.New(poller, log).Run(ctx)
	log.Info("shutdown")
}
