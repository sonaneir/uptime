package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	telegramURL     = "https://api.telegram.org"
	telegramTimeout = 10 * time.Second
	maxResponseSize = 64 << 10
)

// Telegram sends messages to one chat through a bot.
type Telegram struct {
	client  *http.Client
	baseURL string
	token   string
	chatID  string
}

// NewTelegram returns a sender for the given bot and chat.
func NewTelegram(token, chatID string) *Telegram {
	return &Telegram{
		client:  &http.Client{Timeout: telegramTimeout},
		baseURL: telegramURL,
		token:   token,
		chatID:  chatID,
	}
}

// Send delivers one alert.
func (t *Telegram) Send(ctx context.Context, alert Alert) error {
	body, err := json.Marshal(map[string]any{
		"chat_id":              t.chatID,
		"text":                 telegramText(alert),
		"parse_mode":           "HTML",
		"link_preview_options": map[string]bool{"is_disabled": true},
	})
	if err != nil {
		return fmt.Errorf("encode telegram message: %w", err)
	}

	endpoint := t.baseURL + "/bot" + t.token + "/sendMessage"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create telegram request: %w", withoutURL(err))
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("send telegram message: %w", withoutURL(err))
	}
	defer func() { _ = resp.Body.Close() }()

	var answer struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseSize)).Decode(&answer); err != nil {
		return fmt.Errorf("telegram answered with status %d and an unreadable body: %w", resp.StatusCode, err)
	}

	if !answer.OK {
		return fmt.Errorf("telegram answered with status %d: %s", resp.StatusCode, answer.Description)
	}

	return nil
}

// telegramText formats the alert with the few HTML tags that Telegram knows.
func telegramText(a Alert) string {
	text := "<b>" + html.EscapeString(a.Title()) + "</b>\n"
	if !a.Down {
		text += "Was down for <b>" + a.Downtime() + "</b>\n"
	}

	period := a.Period()
	if a.Down {
		period = "Since " + period
	}

	return text + "<blockquote>" + html.EscapeString(a.Reason) + "</blockquote>\n" + period + "\n" + html.EscapeString(a.Target)
}

// withoutURL drops the request URL from the error, because the URL contains the bot token.
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}

	return err
}
