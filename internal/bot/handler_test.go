package bot

import (
	"context"
	"testing"
)

type userRow struct {
	id   int64
	name string
}

type savedBook struct {
	authorID int64
	title    string
	userID   int64
}

type fakeStore struct {
	users   map[int64]userRow
	authors map[string]int64
	books   []savedBook
	nextID  int64
	upserts int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:   map[int64]userRow{},
		authors: map[string]int64{},
	}
}

func (f *fakeStore) UpsertUser(ctx context.Context, telegramID int64, name string) (int64, error) {
	f.upserts++
	if row, ok := f.users[telegramID]; ok {
		row.name = name
		f.users[telegramID] = row
		return row.id, nil
	}
	f.nextID++
	f.users[telegramID] = userRow{id: f.nextID, name: name}
	return f.nextID, nil
}

func (f *fakeStore) FindUser(ctx context.Context, telegramID int64) (int64, bool, error) {
	row, ok := f.users[telegramID]
	if !ok {
		return 0, false, nil
	}
	return row.id, true, nil
}

func (f *fakeStore) FindOrCreateAuthor(ctx context.Context, name string) (int64, error) {
	if id, ok := f.authors[name]; ok {
		return id, nil
	}
	f.nextID++
	f.authors[name] = f.nextID
	return f.nextID, nil
}

func (f *fakeStore) CreateBookStatus(ctx context.Context, authorID int64, title string, userID int64) error {
	f.books = append(f.books, savedBook{authorID: authorID, title: title, userID: userID})
	return nil
}

type fakeSender struct {
	texts []string
}

func (f *fakeSender) SendMessage(ctx context.Context, chatID int64, text string, replyMarkup string) error {
	f.texts = append(f.texts, text, replyMarkup)
	return nil
}

func TestStartThenBook(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	handler := New(store, sender)
	ctx := context.Background()
	msg := Message{ChatID: 10, UserID: 10, FirstName: "Anna", LastName: "Karenina"}

	msg.Text = "/start@ReadTrackBot"
	if err := handler.Handle(ctx, msg); err != nil {
		t.Fatalf("start: %v", err)
	}
	msg.Text = "/start_book"
	if err := handler.Handle(ctx, msg); err != nil {
		t.Fatalf("start_book: %v", err)
	}
	if store.upserts != 1 {
		t.Fatalf("start_book updated user, upserts=%d", store.upserts)
	}
	msg.Text = "  "
	if err := handler.Handle(ctx, msg); err != nil {
		t.Fatalf("blank author: %v", err)
	}
	msg.Text = "Tolstoy"
	if err := handler.Handle(ctx, msg); err != nil {
		t.Fatalf("author: %v", err)
	}
	msg.Text = "War and Peace"
	if err := handler.Handle(ctx, msg); err != nil {
		t.Fatalf("title: %v", err)
	}

	if len(store.users) != 1 || store.users[10].name != "Anna Karenina" {
		t.Fatalf("user = %+v", store.users)
	}
	if len(store.books) != 1 {
		t.Fatalf("books = %+v", store.books)
	}
	book := store.books[0]
	if book.title != "War and Peace" || book.userID != store.users[10].id || book.authorID != store.authors["Tolstoy"] {
		t.Fatalf("book = %+v", book)
	}
	want := []string{msgRegistered, msgAskAuthor, msgAskAuthor, msgAskTitle, "Книга «War and Peace» добавлена."}
	if len(sender.texts) != len(want) {
		t.Fatalf("replies = %#v", sender.texts)
	}
	for i := range want {
		if sender.texts[i] != want[i] {
			t.Fatalf("reply %d = %q, want %q", i, sender.texts[i], want[i])
		}
	}
}

func TestStartUpdatesSameUser(t *testing.T) {
	store := newFakeStore()
	handler := New(store, &fakeSender{})
	ctx := context.Background()

	first := Message{ChatID: 1, UserID: 7, FirstName: "Anna", Text: "/start"}
	if err := handler.Handle(ctx, first); err != nil {
		t.Fatalf("first start: %v", err)
	}
	second := Message{ChatID: 1, UserID: 7, FirstName: "Anna", LastName: "K", Text: "/start"}
	if err := handler.Handle(ctx, second); err != nil {
		t.Fatalf("second start: %v", err)
	}
	if len(store.users) != 1 {
		t.Fatalf("users = %+v", store.users)
	}
	if store.users[7].name != "Anna K" {
		t.Fatalf("name = %q", store.users[7].name)
	}
}

func TestStartBookWithoutRegistration(t *testing.T) {
	store := newFakeStore()
	sender := &fakeSender{}
	handler := New(store, sender)

	err := handler.Handle(context.Background(), Message{ChatID: 3, UserID: 3, Text: "/start_book"})
	if err != nil {
		t.Fatalf("start_book: %v", err)
	}
	if len(store.users) != 0 || store.upserts != 0 || len(store.authors) != 0 || len(store.books) != 0 {
		t.Fatalf("store changed: %+v", store)
	}
	if len(sender.texts) != 1 || sender.texts[0] != msgNeedStart {
		t.Fatalf("replies = %#v", sender.texts)
	}
}

func TestStartBookDoesNotChangeUser(t *testing.T) {
	store := newFakeStore()
	store.users[5] = userRow{id: 42, name: "Anna"}
	sender := &fakeSender{}
	handler := New(store, sender)

	err := handler.Handle(context.Background(), Message{ChatID: 5, UserID: 5, FirstName: "Other", Text: "/start_book"})
	if err != nil {
		t.Fatalf("start_book: %v", err)
	}
	if store.upserts != 0 || store.users[5].name != "Anna" || store.users[5].id != 42 {
		t.Fatalf("user changed: %+v upserts=%d", store.users[5], store.upserts)
	}
	if len(sender.texts) != 1 || sender.texts[0] != msgAskAuthor {
		t.Fatalf("replies = %#v", sender.texts)
	}
}

func TestCommandResetsDialog(t *testing.T) {
	store := newFakeStore()
	store.users[5] = userRow{id: 42, name: "Anna"}
	handler := New(store, &fakeSender{})
	ctx := context.Background()

	if err := handler.Handle(ctx, Message{ChatID: 5, UserID: 5, Text: "/start_book"}); err != nil {
		t.Fatalf("start_book: %v", err)
	}
	if err := handler.Handle(ctx, Message{ChatID: 5, UserID: 5, FirstName: "Anna", Text: "/start"}); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := handler.Handle(ctx, Message{ChatID: 5, UserID: 5, Text: "Tolstoy"}); err != nil {
		t.Fatalf("text: %v", err)
	}
	if len(store.authors) != 0 || len(store.books) != 0 {
		t.Fatalf("dialog continued, authors=%v books=%v", store.authors, store.books)
	}
}
