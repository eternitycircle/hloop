package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"hloop/internal/store"
)

func (d *Dispatcher) postJSON(url string, payload any, extraHeaders map[string]string) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	client := d.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), url, "<redacted-url>"))
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}

func formatPlainEvent(ev Event) string {
	em := emoji[ev.Kind]
	var sb strings.Builder
	if em != "" {
		sb.WriteString(em + " ")
	}
	if ev.Title != "" {
		sb.WriteString(ev.Title)
	}
	if ev.Body != "" {
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(ev.Body)
	}
	return sb.String()
}

// SendSlack posts an event to a Slack Incoming Webhook.
func (d *Dispatcher) SendSlack(ev Event) error {
	u := store.ResolveSecret(d.G.Slack.WebhookURL)
	if u == "" {
		return fmt.Errorf("slack webhook URL is empty")
	}
	return d.postJSON(u, map[string]string{"text": formatPlainEvent(ev)}, nil)
}

// SendDiscord posts an event to a Discord Webhook.
func (d *Dispatcher) SendDiscord(ev Event) error {
	u := store.ResolveSecret(d.G.Discord.WebhookURL)
	if u == "" {
		return fmt.Errorf("discord webhook URL is empty")
	}
	content := formatPlainEvent(ev)
	if len(content) > 1900 {
		content = content[:1900] + "…"
	}
	return d.postJSON(u, map[string]string{"content": content}, nil)
}

// SendTeams posts an event to a Microsoft Teams Incoming Webhook (Adaptive Card / MessageCard).
func (d *Dispatcher) SendTeams(ev Event) error {
	u := store.ResolveSecret(d.G.Teams.WebhookURL)
	if u == "" {
		return fmt.Errorf("teams webhook URL is empty")
	}
	payload := map[string]any{
		"@type":      "MessageCard",
		"@context":   "http://schema.org/extensions",
		"summary":    ev.Title,
		"themeColor": "0076D7",
		"title":      ev.Title,
		"text":       ev.Body,
	}
	return d.postJSON(u, payload, nil)
}

// SendWebhook posts a structured JSON event to a generic webhook URL.
// If Webhook.Secret is configured (directly or via env:VAR), it signs the body
// with HMAC-SHA256 in the X-Hloop-Signature-256 header.
func (d *Dispatcher) SendWebhook(ev Event) error {
	u := store.ResolveSecret(d.G.Webhook.URL)
	if u == "" {
		return fmt.Errorf("webhook URL is empty")
	}
	bodyObj := map[string]any{
		"kind":     ev.Kind,
		"title":    ev.Title,
		"body":     ev.Body,
		"priority": ev.Priority,
		"project":  ev.Project,
		"ref":      ev.Ref,
	}
	b, err := json.Marshal(bodyObj)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if sec := store.ResolveSecret(d.G.Webhook.Secret); sec != "" {
		mac := hmac.New(sha256.New, []byte(sec))
		_, _ = mac.Write(b)
		req.Header.Set("X-Hloop-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := d.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
