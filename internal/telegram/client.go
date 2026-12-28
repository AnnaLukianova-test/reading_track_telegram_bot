package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

const (
	pollTimeout = 25
	httpTimeout = 35 * time.Second
	// telegram api
	telegramApiUrl                   = "https://api.telegram.org/bot"
	telegramApiGetUpdatesMethodName  = "getUpdates"
	telegramApiSendMessageMethodName = "sendMessage"
)

type Client struct {
	token  string
	http   *http.Client
	logger *slog.Logger
}

type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

type CallbackQuery struct {
	Data string   `json:"data"`
	From *User    `json:"from"`
	Chat Chat     `json:"chat"`
	Mess *Message `json:"message"`
}

type Message struct {
	Text string `json:"text"`
	From *User  `json:"from"`
	Chat Chat   `json:"chat"`
}

type User struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type Chat struct {
	ID int64 `json:"id"`
}

func NewClient(token string, log *slog.Logger) *Client {
	return &Client{
		token:  token,
		http:   &http.Client{Timeout: httpTimeout},
		logger: log,
	}
}

func (u *Update) IsMessage() bool {
	return u.Message != nil
}

func (c *Client) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	payload := map[string]any{
		"offset":          offset,
		"timeout":         pollTimeout,
		"allowed_updates": []string{"message", "callback_query"},
	}
	var updates []Update
	if err := c.post(ctx, telegramApiGetUpdatesMethodName, payload, &updates); err != nil {
		return nil, err
	}
	if updates == nil {
		updates = []Update{}
	}
	return updates, nil
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, reply_markup map[string]any) error {
	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}

	if reply_markup != nil {
		payload["reply_markup"] = reply_markup
	}

	return c.post(ctx, telegramApiSendMessageMethodName, payload, nil)
}

func (c *Client) post(ctx context.Context, method string, payload any, dest any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode %s: %w", method, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create %s request: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)

	if err != nil {
		return fmt.Errorf("telegram %s: %w", method, err)
	}

	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if err != nil {
		return fmt.Errorf("read %s: %w", method, err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram %s: status %d, resp.body %s, body %s", method, resp.StatusCode, string(raw), body)
	}

	var envelope struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}

	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("decode %s: %w", method, err)
	}

	if !envelope.OK {
		if envelope.Description == "" {
			envelope.Description = "request failed"
		}
		return fmt.Errorf("telegram %s: %s", method, envelope.Description)
	}

	if dest != nil && len(envelope.Result) > 0 && string(envelope.Result) != "null" {
		//
		x, _ := json.Marshal(envelope.Result)
		c.logger.Info(string(x))
		//

		if err := json.Unmarshal(envelope.Result, dest); err != nil {
			return fmt.Errorf("decode %s result: %w", method, err)
		}
	}

	return nil
}

func (c *Client) endpoint(method string) string {
	return telegramApiUrl + c.token + "/" + method
}
