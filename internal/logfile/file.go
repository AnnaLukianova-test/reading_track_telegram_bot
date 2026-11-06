package logfile

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type File struct {
	mu sync.Mutex
	f  *os.File
}

func Open(path string) (*File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}
	return &File{f: f}, nil
}

func (l *File) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.f.Close()
}

func (l *File) Write(ctx context.Context, telegramID int64, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(message)
	line := fmt.Sprintf("time=%s telegram_id=%d message=%s\n", time.Now().UTC().Format(time.RFC3339), telegramID, message)

	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.f.WriteString(line); err != nil {
		return fmt.Errorf("write telegram log: %w", err)
	}
	return nil
}
