package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"domain-monitor/internal/logging"
)

var ErrEmptyWebhookURL = errors.New("discord webhook URL is empty")

type Client struct {
	httpClient *http.Client
}

func NewClient(httpClient *http.Client) *Client {
	return &Client{
		httpClient: httpClient,
	}
}

// SendWebhook sends Discord embed payload to the specified webhook URL
func (c *Client) SendWebhook(ctx context.Context, webhookURL string, payload WebhookPayload) error {
	if webhookURL == "" {
		return ErrEmptyWebhookURL
	}

	payload.Username = "Domain Monitor"

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal discord payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("failed to create discord request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "DomainMonitor/1.0 (Discord Notifier)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to dispatch discord webhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		logging.Error("discord webhook delivery error", logging.Fields{
			"status_code": resp.StatusCode,
			"response":    string(respBody),
		})
		return fmt.Errorf("discord returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return nil
}

// TestWebhook dispatches a validation test notification
func (c *Client) TestWebhook(ctx context.Context, webhookURL string) error {
	embed := Embed{
		Title:       "🔔 Teste de Notificação — Domain Monitor",
		Description: "As notificações do Discord estão configuradas e operando com sucesso!",
		Color:       ColorGreen,
		Fields: []Field{
			{Name: "Status", Value: "✅ Conectado", Inline: true},
			{Name: "Ambiente", Value: "Produção", Inline: true},
		},
		Footer: &Footer{
			Text: "Domain Monitor • Teste de Integração",
		},
		Timestamp: time.Now().UTC(),
	}

	payload := WebhookPayload{
		Embeds: []Embed{embed},
	}

	return c.SendWebhook(ctx, webhookURL, payload)
}
