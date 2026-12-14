package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hloop/internal/store"
)

var defaultPlatformHTTP = &http.Client{Timeout: 20 * time.Second}

// SlackManifestURL returns a 1-click Slack App Manifest URL that pre-configures
// Socket Mode, bot scopes, and DM/channel permissions for hloop.
func SlackManifestURL() string {
	manifest := `{"display_information":{"name":"hloop","description":"Supervise autonomous coding loops"},"features":{"bot_user":{"display_name":"hloop","always_online":true}},"oauth_config":{"scopes":{"bot":["chat:write","im:history","im:read","channels:read","groups:read"]}},"settings":{"socket_mode_enabled":true,"interactivity":{"is_enabled":true},"event_subscriptions":{"bot_events":["message.im"]}}}`
	return "https://api.slack.com/apps?new_app=1&manifest_json=" + url.QueryEscape(manifest)
}

type ChannelInfo struct {
	ID   string
	Name string
}

// SlackListChannels lists accessible Slack channels using a bot token (xoxb-...).
func SlackListChannels(ctx context.Context, client *http.Client, baseURL, botToken string) ([]ChannelInfo, error) {
	if client == nil {
		client = defaultPlatformHTTP
	}
	if baseURL == "" {
		baseURL = "https://slack.com/api"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/conversations.list?types=public_channel,private_channel&limit=50", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+store.ResolveSecret(botToken))
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var res struct {
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		Channels []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"channels"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, fmt.Errorf("slack conversations.list: %s", res.Error)
	}
	out := make([]ChannelInfo, 0, len(res.Channels))
	for _, c := range res.Channels {
		out = append(out, ChannelInfo{ID: c.ID, Name: c.Name})
	}
	return out, nil
}

// SendSlackBot posts an event to a Slack channel using the Web API (chat.postMessage).
func (d *Dispatcher) SendSlackBot(ctx context.Context, baseURL string, ev Event) error {
	tok := store.ResolveSecret(d.G.Slack.BotToken)
	if tok == "" || d.G.Slack.ChannelID == "" {
		return fmt.Errorf("slack bot_token and channel_id required")
	}
	if baseURL == "" {
		baseURL = "https://slack.com/api"
	}
	payload := map[string]string{
		"channel": d.G.Slack.ChannelID,
		"text":    formatPlainEvent(ev),
	}
	return d.postJSON(strings.TrimRight(baseURL, "/")+"/chat.postMessage", payload, map[string]string{
		"Authorization": "Bearer " + tok,
	})
}

// SendDiscordBot posts an event to a Discord channel using a Bot token.
func (d *Dispatcher) SendDiscordBot(ctx context.Context, baseURL string, ev Event) error {
	tok := store.ResolveSecret(d.G.Discord.BotToken)
	if tok == "" || d.G.Discord.ChannelID == "" {
		return fmt.Errorf("discord bot_token and channel_id required")
	}
	if baseURL == "" {
		baseURL = "https://discord.com/api/v10"
	}
	content := formatPlainEvent(ev)
	if len(content) > 1900 {
		content = content[:1900] + "…"
	}
	u := fmt.Sprintf("%s/channels/%s/messages", strings.TrimRight(baseURL, "/"), url.PathEscape(d.G.Discord.ChannelID))
	return d.postJSON(u, map[string]string{"content": content}, map[string]string{
		"Authorization": "Bot " + tok,
	})
}

// DeviceCodeResp is returned by Microsoft Entra ID OAuth 2.0 Device Code Flow.
type DeviceCodeResp struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
	Message         string `json:"message"`
}

// TeamsStartDeviceCode begins Microsoft Entra ID Device Code SSO flow (no client secret needed).
func TeamsStartDeviceCode(ctx context.Context, client *http.Client, authBase, tenantID, clientID string) (DeviceCodeResp, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if authBase == "" {
		authBase = "https://login.microsoftonline.com"
	}
	if tenantID == "" {
		tenantID = "common"
	}
	form := url.Values{
		"client_id": {clientID},
		"scope":     {"https://graph.microsoft.com/ChannelMessage.Send https://graph.microsoft.com/Team.ReadBasic.All https://graph.microsoft.com/Channel.ReadBasic.All offline_access"},
	}
	u := fmt.Sprintf("%s/%s/oauth2/v2.0/devicecode", strings.TrimRight(authBase, "/"), url.PathEscape(tenantID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return DeviceCodeResp{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return DeviceCodeResp{}, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return DeviceCodeResp{}, fmt.Errorf("entra devicecode HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var out DeviceCodeResp
	if err := json.Unmarshal(b, &out); err != nil {
		return DeviceCodeResp{}, err
	}
	return out, nil
}

// SendTeamsGraph posts an event to a Microsoft Teams channel via Microsoft Graph API.
func (d *Dispatcher) SendTeamsGraph(ctx context.Context, graphBase string, ev Event) error {
	tok := store.ResolveSecret(d.G.Teams.AccessToken)
	if tok == "" || d.G.Teams.TeamID == "" || d.G.Teams.ChannelID == "" {
		return fmt.Errorf("teams access_token, team_id, and channel_id required")
	}
	if graphBase == "" {
		graphBase = "https://graph.microsoft.com/v1.0"
	}
	u := fmt.Sprintf("%s/teams/%s/channels/%s/messages",
		strings.TrimRight(graphBase, "/"),
		url.PathEscape(d.G.Teams.TeamID),
		url.PathEscape(d.G.Teams.ChannelID),
	)
	payload := map[string]any{
		"body": map[string]string{
			"content": formatPlainEvent(ev),
		},
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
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
		return fmt.Errorf("teams graph HTTP %d", resp.StatusCode)
	}
	return nil
}
