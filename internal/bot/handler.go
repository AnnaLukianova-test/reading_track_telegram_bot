package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"read_track/internal/db"
	"strconv"
	"strings"
	"sync"
)

const (
	msgRegistered = "Вы зарегистрированы."
	msgNeedStart  = "Сначала отправьте /start."
	msgAskAuthor  = "Напишите имя автора."
	msgAskTitle   = "Напишите название книги."
	msgChooseBook = "Выберите книгу, которую хотите отметить прочитанной:"
	msgFinishBook = "Ура! Поздравляем с прочитанной книжкой"
)

type Sender interface {
	SendMessage(ctx context.Context, chatID int64, text string, replyMarkup map[string]any) error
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
	stepFinish
)

type session struct {
	step     step
	userID   int64
	authorID int64
}

type Handler struct {
	store    db.Store
	sender   Sender
	logger   *slog.Logger
	mu       sync.Mutex
	sessions map[int64]*session
}

type boardElement struct {
	Text         string `json:"text"`
	CallbackData any    `json:"callback_data"`
}

type replyMarkup struct {
	Elems [][]*boardElement `json:"inline_keyboard"`
}

func New(store db.Store, sender Sender, logger *slog.Logger) *Handler {
	return &Handler{
		store:    store,
		sender:   sender,
		logger:   logger,
		sessions: make(map[int64]*session),
	}
}

func (h *Handler) Handle(ctx context.Context, msg Message) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.logger.Info("Process command " + msg.Text)

	if name, ok := command(msg.Text); ok {
		delete(h.sessions, msg.UserID)
		switch name {
		case "start":
			return h.start(ctx, msg)
		case "start_book":
			return h.startBook(ctx, msg)
		case "finish_book":
			return h.sendUnfinishedBooks(ctx, msg, h.logger)
		default:
			h.logger.Error("Don't have handler for " + name)
			return nil
		}
	}

	session, ok := h.sessions[msg.UserID]

	if !ok {
		h.logger.Info("No session for " + msg.Text)
		return nil
	}

	switch session.step {
	case stepAuthor:
		return h.saveAuthor(ctx, msg, session)
	case stepTitle:
		return h.saveTitle(ctx, msg, session)
	case stepFinish:
		return h.finishBook(ctx, msg, h.logger)
	default:
		delete(h.sessions, msg.UserID)
		h.logger.Info("Unknown step:" + strconv.Itoa(int(session.step)))
		return nil
	}
}

func (h *Handler) start(ctx context.Context, msg Message) error {
	if _, err := h.store.UpsertUser(ctx, msg.UserID, profileName(msg)); err != nil {
		return fmt.Errorf("register user: %w", err)
	}
	return h.sender.SendMessage(ctx, msg.ChatID, msgRegistered, nil)
}

func (h *Handler) startBook(ctx context.Context, msg Message) error {
	userID, err := h.getUser(ctx, msg)

	if err != nil {
		return err
	}

	h.sessions[msg.UserID] = &session{step: stepAuthor, userID: userID}
	return h.sender.SendMessage(ctx, msg.ChatID, msgAskAuthor, nil)
}

func (h *Handler) finishBook(ctx context.Context, msg Message, logger *slog.Logger) error {
	defer delete(h.sessions, msg.UserID)

	userID, err := h.getUser(ctx, msg)

	if err != nil {
		return err
	}

	bookStId, err := strconv.Atoi(msg.Text)

	if err != nil {
		return err
	}

	h.logger.Info("In process to finish book track with ID: " + msg.Text)
	id, err := h.store.FinishBook(ctx, userID, bookStId)

	if id == 0 {
		return errors.New("Book to finish is not found.")
	}

	if err != nil {
		return err
	}

	return h.sender.SendMessage(ctx, msg.ChatID, msgFinishBook, nil)
}

func (h *Handler) sendUnfinishedBooks(ctx context.Context, msg Message, logger *slog.Logger) error {
	userID, err := h.getUser(ctx, msg)

	if err != nil {
		return err
	}

	h.sessions[msg.UserID] = &session{step: stepFinish, userID: userID}

	unfinishedBooks, e := h.store.FindUnfinishedBooks(ctx, userID)

	if e != nil {
		return err
	}

	boardBookElems := make([][]*boardElement, 0)

	for _, j := range unfinishedBooks {
		boardBookElems = append(boardBookElems, []*boardElement{&boardElement{`"` + j.Title + `" ` + j.Author, j.Id}})
	}

	replyBoardObj := replyMarkup{boardBookElems}
	replyBoardToString, toStrE := json.Marshal(replyBoardObj)

	if toStrE != nil {
		return toStrE
	}

	var replyBoardArr map[string]any

	jError := json.Unmarshal(replyBoardToString, &replyBoardArr)

	if jError != nil {
		return jError
	}

	return h.sender.SendMessage(ctx, msg.ChatID, msgChooseBook, replyBoardArr)
}

// tries to find user in inner database, if not found - redirect user to start
func (h *Handler) getUser(ctx context.Context, msg Message) (int64, error) {
	userID, ok, err := h.store.FindUser(ctx, msg.UserID)

	if err != nil {
		return userID, fmt.Errorf("find user: %w", err)
	}

	if !ok {
		return userID, h.sender.SendMessage(ctx, msg.ChatID, msgNeedStart, nil)
	}

	return userID, nil
}

func (h *Handler) saveAuthor(ctx context.Context, msg Message, session *session) error {
	name := strings.TrimSpace(msg.Text)
	if name == "" {
		return h.sender.SendMessage(ctx, msg.ChatID, msgAskAuthor, nil)
	}
	authorID, err := h.store.FindOrCreateAuthor(ctx, name)
	if err != nil {
		return fmt.Errorf("save author: %w", err)
	}
	session.step = stepTitle
	session.authorID = authorID
	return h.sender.SendMessage(ctx, msg.ChatID, msgAskTitle, nil)
}

func (h *Handler) saveTitle(ctx context.Context, msg Message, session *session) error {
	title := strings.TrimSpace(msg.Text)
	if title == "" {
		return h.sender.SendMessage(ctx, msg.ChatID, msgAskTitle, nil)
	}
	if err := h.store.CreateBookStatus(ctx, session.authorID, title, session.userID); err != nil {
		return fmt.Errorf("save book: %w", err)
	}
	delete(h.sessions, msg.UserID)
	return h.sender.SendMessage(ctx, msg.ChatID, fmt.Sprintf("Книга «%s» добавлена.", title), nil)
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
