package config

import (
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL      string
	TelegramBotToken string
	LogFile          string
}

func Load() (Config, error) {
	logFile := os.Getenv("LOG_FILE")
	if logFile == "" {
		logFile = "logs/telegram.log"
	}
	cfg := Config{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
		LogFile:          logFile,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.TelegramBotToken == "" {
		return Config{}, fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}
	return cfg, nil
}
