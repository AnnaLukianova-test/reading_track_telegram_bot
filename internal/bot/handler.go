package bot

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

const (
	msgRegistered = "Вы зарегистрированы."
	msgNeedStart  = "Сначала отправьте /start."
	msgAskAuthor  = "Напишите имя автора."
	msgAskTitle   = "Напишите название книги."
)

type Store interface {
	UpsertUser(ctx context.Context, telegramID int64, name string) (int64, error)
	FindUser(ctx context.Context, telegramID int64) (int64, bool, error)
	FindOrCreateAuthor(ctx context.Context, name string) (int64, error)
	CreateBookStatus(ctx context.Context, authorID int64, title string, userID int64) error
}

type Sender interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
}

type Message struct {
	ChatID    int64
	UserID    int64
	FirstName string
	LastName  string
	Username  string
	Text      string
}

type step int

const (
	stepAuthor step = iota
	stepTitle
)

type session struct {
	step     step
	userID   int64
	authorID int64
}

type Handler struct {
	store    Store
	sender   Sender
	mu       sync.Mutex
	sessions map[int64]*session
}

func New(store Store, sender Sender) *Handler {
	return &Handler{
		store:    store,
		sender:   sender,
		sessions: make(map[int64]*session),
	}
}

func (h *Handler) Handle(ctx context.Context, msg Message) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	if name, ok := command(msg.Text); ok {
		delete(h.sessions, msg.UserID)
		switch name {
		case "start":
			return h.start(ctx, msg)
		case "start_book":
			return h.startBook(ctx, msg)
		default:
			return nil
		}
	}

	session, ok := h.sessions[msg.UserID]
	if !ok {
		return nil
	}
	switch session.step {
	case stepAuthor:
		return h.saveAuthor(ctx, msg, session)
	case stepTitle:
		return h.saveTitle(ctx, msg, session)
	default:
		delete(h.sessions, msg.UserID)
		return nil
	}
}

func (h *Handler) start(ctx context.Context, msg Message) error {
	if _, err := h.store.UpsertUser(ctx, msg.UserID, profileName(msg)); err != nil {
		return fmt.Errorf("register user: %w", err)
	}
	return h.sender.SendMessage(ctx, msg.ChatID, msgRegistered)
}

func (h *Handler) startBook(ctx context.Context, msg Message) error {
	userID, err := h.getUser(ctx, msg)

	if err != nil {
		return err
	}
	
	h.sessions[msg.UserID] = &session{step: stepAuthor, userID: userID}
	return h.sender.SendMessage(ctx, msg.ChatID, msgAskAuthor)
}

// tries to find user in inner database, if not found - redirect user to start
func (h *Handler) getUser(ctx context.Context, msg Message) (int64,error) {
	userID, ok, err := h.store.FindUser(ctx, msg.UserID)
	
	if err != nil {
		return userID, fmt.Errorf("find user: %w", err)
	}

	if !ok {
		return userID, h.sender.SendMessage(ctx, msg.ChatID, msgNeedStart)
	}

	return userID, nil
}

func (h *Handler) saveAuthor(ctx context.Context, msg Message, session *session) error {
	name := strings.TrimSpace(msg.Text)
	if name == "" {
		return h.sender.SendMessage(ctx, msg.ChatID, msgAskAuthor)
	}
	authorID, err := h.store.FindOrCreateAuthor(ctx, name)
	if err != nil {
		return fmt.Errorf("save author: %w", err)
	}
	session.step = stepTitle
	session.authorID = authorID
	return h.sender.SendMessage(ctx, msg.ChatID, msgAskTitle)
}

func (h *Handler) saveTitle(ctx context.Context, msg Message, session *session) error {
	title := strings.TrimSpace(msg.Text)
	if title == "" {
		return h.sender.SendMessage(ctx, msg.ChatID, msgAskTitle)
	}
	if err := h.store.CreateBookStatus(ctx, session.authorID, title, session.userID); err != nil {
		return fmt.Errorf("save book: %w", err)
	}
	delete(h.sessions, msg.UserID)
	return h.sender.SendMessage(ctx, msg.ChatID, fmt.Sprintf("Книга «%s» добавлена.", title))
}

func command(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || text[0] != '/' {
		return "", false
	}
	field := strings.Fields(text)[0]
	field = strings.TrimPrefix(field, "/")
	if i := strings.IndexByte(field, '@'); i >= 0 {
		field = field[:i]
	}
	if field == "" {
		return "", false
	}
	return field, true
}

func profileName(msg Message) string {
	name := strings.TrimSpace(strings.TrimSpace(msg.FirstName) + " " + strings.TrimSpace(msg.LastName))
	if name == "" {
		name = strings.TrimSpace(msg.Username)
	}
	if name == "" {
		return "user"
	}
	return name
}
