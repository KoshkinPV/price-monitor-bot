package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"
)

// Notifier sends alert messages.
type Notifier interface {
	Send(ctx context.Context, text string) error
}

// TelegramClient sends messages via Telegram Bot API.
// If token or chatID is empty, it falls back to logging (dry-run mode).
type TelegramClient struct {
	token  string
	chatID string
	client *http.Client
	apiURL string
}

func NewTelegramClient(token, chatID string) *TelegramClient {
	return &TelegramClient{
		token:  token,
		chatID: chatID,
		client: &http.Client{Timeout: 10 * time.Second},
		apiURL: "https://api.telegram.org",
	}
}

func (t *TelegramClient) Send(ctx context.Context, text string) error {
	if t.token == "" || t.chatID == "" {
		log.Printf("[DRY-RUN TELEGRAM]\n%s", text)
		return nil
	}

	payload, err := json.Marshal(map[string]any{
		"chat_id":                  t.chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	})
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", t.apiURL, t.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("telegram API returned status %d", resp.StatusCode)
	}
	return nil
}
