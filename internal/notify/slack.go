package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// slackEscaper replaces the characters that Slack treats as formatting.
var slackEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

const (
	slackTimeout = 10 * time.Second
	// maxSlackHeader is the longest header that Slack accepts.
	maxSlackHeader = 150
)

// Slack sends messages to one channel through a webhook.
type Slack struct {
	client     *http.Client
	webhookURL string
}

// NewSlack returns a sender for the given webhook.
func NewSlack(webhookURL string) *Slack {
	return &Slack{
		client:     &http.Client{Timeout: slackTimeout},
		webhookURL: webhookURL,
	}
}

// Send delivers one alert.
func (s *Slack) Send(ctx context.Context, alert Alert) error {
	body, err := json.Marshal(newSlackMessage(alert))
	if err != nil {
		return fmt.Errorf("encode slack message: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create slack request: %w", withoutURL(err))
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("send slack message: %w", withoutURL(err))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusOK {
		return nil
	}

	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return fmt.Errorf("slack answered with status %d and an unreadable body: %w", resp.StatusCode, err)
	}

	return fmt.Errorf("slack answered with status %d: %s", resp.StatusCode, answer)
}
