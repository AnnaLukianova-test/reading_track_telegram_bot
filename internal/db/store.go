package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DbStore struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *DbStore {
	return &DbStore{pool: pool}
}

type Store interface {
	UpsertUser(ctx context.Context, telegramID int64, name string) (int64, error)
	FindUser(ctx context.Context, telegramID int64) (int64, bool, error)
	FindOrCreateAuthor(ctx context.Context, name string) (int64, error)
	CreateBookStatus(ctx context.Context, authorID int64, title string, userID int64) error
	FindUnfinishedBooks(ctx context.Context, userID int64) ([]ReaderBook, error)
	FinishBook(ctx context.Context, UserID int64, BookTrackID int) (int, error)
}

type ReaderBook struct {
	Id       int
	ReaderId int
	Author   string
	Title    string
}

func (rb *ReaderBook) FullTitle() string {
	return `"` + rb.Title + `" ` + rb.Author
}

func (s *DbStore) UpsertUser(ctx context.Context, telegramID int64, name string) (int64, error) {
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

func (s *DbStore) FindUser(ctx context.Context, telegramID int64) (int64, bool, error) {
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

func (s *DbStore) FinishBook(ctx context.Context, UserID int64, BookTrackID int) (int, error) {
	var id int64

	err := s.pool.QueryRow(ctx, `
		UPDATE reading_status
		SET finished_at=now()
		WHERE finished_at IS NULL AND user_id=$1 AND id=$2
		RETURNING id
	`, UserID, BookTrackID).Scan(&id)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}

	return BookTrackID, err
}

func (s *DbStore) FindUnfinishedBooks(ctx context.Context, UserID int64) ([]ReaderBook, error) {
	arr := make([]ReaderBook, 0)

	query_res, err := s.pool.Query(ctx, `
		SELECT rt.id, rt.user_id, b.title, a.name FROM reading_status rt
		INNER JOIN book b ON b.id=rt.book_id
		INNER JOIN book_author a ON b.author_id=a.id
		WHERE user_id = $1 AND finished_at IS NULL
	`, UserID)

	if errors.Is(err, pgx.ErrNoRows) {
		return arr, nil
	}

	if err != nil {
		return arr, err
	}

	for query_res.Next() {
		var rb ReaderBook

		err := query_res.Scan(&rb.Id, &rb.ReaderId, &rb.Title, &rb.Author)
		if err != nil {
			return arr, err
		}

		arr = append(arr, rb)
	}

	defer query_res.Close()

	fmt.Print(query_res)

	return arr, nil
}

func (s *DbStore) FindOrCreateAuthor(ctx context.Context, name string) (int64, error) {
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

func (s *DbStore) CreateBookStatus(ctx context.Context, authorID int64, title string, userID int64) error {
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
		INSERT INTO reading_status (book_id, started_at, user_id)
		VALUES ($1, now(), $2)
	`, bookID, userID)
	if err != nil {
		return fmt.Errorf("insert reading status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit book: %w", err)
	}
	return nil
}
