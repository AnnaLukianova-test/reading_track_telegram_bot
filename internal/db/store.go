package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) UpsertUser(ctx context.Context, telegramID int64, name string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (telegram_id, name)
		VALUES ($1, $2)
		ON CONFLICT (telegram_id) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, telegramID, name).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert user: %w", err)
	}
	return id, nil
}

func (s *Store) FindUser(ctx context.Context, telegramID int64) (int64, bool, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM users WHERE telegram_id = $1
	`, telegramID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find user: %w", err)
	}
	return id, true, nil
}

func (s *Store) FindOrCreateAuthor(ctx context.Context, name string) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin author tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(ctx, `
		SELECT id FROM book_author WHERE name = $1 ORDER BY id LIMIT 1
	`, name).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `
			INSERT INTO book_author (name) VALUES ($1) RETURNING id
		`, name).Scan(&id)
	}
	if err != nil {
		return 0, fmt.Errorf("save author: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit author: %w", err)
	}
	return id, nil
}

func (s *Store) CreateBookStatus(ctx context.Context, authorID int64, title string, userID int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin book tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var bookID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO book (author_id, title, added_by)
		VALUES ($1, $2, $3)
		RETURNING id
	`, authorID, title, userID).Scan(&bookID)
	if err != nil {
		return fmt.Errorf("insert book: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO reading_status (book_id, started_at)
		VALUES ($1, now())
	`, bookID)
	if err != nil {
		return fmt.Errorf("insert reading status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit book: %w", err)
	}
	return nil
}
