package logfile

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteAppendsTelegramID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telegram.log")
	log, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	ctx := context.Background()
	if err := log.Write(ctx, 77, "/start"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := log.Write(ctx, 77, "line\nbreak"); err != nil {
		t.Fatalf("write newline: %v", err)
	}
	if err := log.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %#v", lines)
	}
	if !strings.Contains(lines[0], "telegram_id=77") || !strings.Contains(lines[0], "message=/start") {
		t.Fatalf("first line = %q", lines[0])
	}
	if strings.Contains(lines[1], "\n") || !strings.Contains(lines[1], "message=line break") {
		t.Fatalf("second line = %q", lines[1])
	}
}
