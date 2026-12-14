package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hloop/internal/store"
)

// HandlePlatformCommand enforces corporate channel policy, immutable-ID RBAC,
// audit logging, and TOTP 2FA (via Bot.Exec) for inbound Slack, Discord, or
// Microsoft Teams commands.
func HandlePlatformCommand(ctx context.Context, b *Bot, channel, userID, text string) Reply {
	ch := strings.ToLower(strings.TrimSpace(channel))
	uid := strings.TrimSpace(userID)
	actor := ch + ":" + uid

	if !store.ChannelAllowed(b.G, ch) {
		_ = store.AppendAudit(store.Project{}, store.AuditEvent{
			Actor: actor, Action: "remote.policy_denied", Outcome: "denied", Detail: "channel disabled by policy",
		})
		return Reply{Text: "This notification channel is disabled by policy."}
	}

	role := store.EffectiveRole(b.G, ch, uid)
	if role == "" {
		_ = store.AppendAudit(store.Project{}, store.AuditEvent{
			Actor: actor, Action: "remote.auth_denied", Outcome: "denied", Detail: "unauthorised immutable user ID",
		})
		return Reply{} // silently ignore unauthorised users (same as Telegram)
	}

	cmd, _ := splitCmd(text)
	if strings.HasPrefix(cmd, "/") && !store.RoleAllows(role, cmd) {
		_ = store.AppendAudit(store.Project{}, store.AuditEvent{
			Actor: actor, Action: "remote.rbac_denied", Target: cmd, Outcome: "denied", Detail: "role " + role + " not permitted",
		})
		return Reply{Text: fmt.Sprintf("Permission denied: your role (%s) cannot run %s.", role, cmd)}
	}

	return b.Exec(ctx, text, nil)
}

// InboundMessage is a normalized message polled from Slack, Discord, or Teams.
type InboundMessage struct {
	ID     string
	UserID string
	Text   string
}

// PollSlackMessages fetches recent messages from a Slack channel since oldestTS.
func PollSlackMessages(ctx context.Context, client *http.Client, baseURL, botToken, channelID, oldestTS string) ([]InboundMessage, string, error) {
	if client == nil {
		client = defaultPlatformHTTP
	}
	if baseURL == "" {
		baseURL = "https://slack.com/api"
	}
	u := fmt.Sprintf("%s/conversations.history?channel=%s&limit=10", strings.TrimRight(baseURL, "/"), url.QueryEscape(channelID))
	if oldestTS != "" {
		u += "&oldest=" + url.QueryEscape(oldestTS)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, oldestTS, err
	}
	req.Header.Set("Authorization", "Bearer "+store.ResolveSecret(botToken))
	resp, err := client.Do(req)
	if err != nil {
		return nil, oldestTS, err
	}
	defer resp.Body.Close()
	var res struct {
		OK       bool   `json:"ok"`
		Error    string `json:"error"`
		Messages []struct {
			TS    string `json:"ts"`
			User  string `json:"user"`
			BotID string `json:"bot_id"`
			Text  string `json:"text"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, oldestTS, err
	}
	if !res.OK {
		return nil, oldestTS, fmt.Errorf("slack history: %s", res.Error)
	}
	newest := oldestTS
	var out []InboundMessage
	for i := len(res.Messages) - 1; i >= 0; i-- {
		m := res.Messages[i]
		if m.TS > newest {
			newest = m.TS
		}
		if m.BotID != "" || m.User == "" || m.TS == oldestTS {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(m.Text), "/") {
			out = append(out, InboundMessage{ID: m.TS, UserID: m.User, Text: m.Text})
		}
	}
	return out, newest, nil
}

// PollDiscordMessages fetches recent messages from a Discord channel after afterID.
func PollDiscordMessages(ctx context.Context, client *http.Client, baseURL, botToken, channelID, afterID string) ([]InboundMessage, string, error) {
	if client == nil {
		client = defaultPlatformHTTP
	}
	if baseURL == "" {
		baseURL = "https://discord.com/api/v10"
	}
	u := fmt.Sprintf("%s/channels/%s/messages?limit=10", strings.TrimRight(baseURL, "/"), url.PathEscape(channelID))
	if afterID != "" {
		u += "&after=" + url.QueryEscape(afterID)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, afterID, err
	}
	req.Header.Set("Authorization", "Bot "+store.ResolveSecret(botToken))
	resp, err := client.Do(req)
	if err != nil {
		return nil, afterID, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, afterID, fmt.Errorf("discord messages HTTP %d", resp.StatusCode)
	}
	var msgs []struct {
		ID      string `json:"id"`
		Content string `json:"content"`
		Author  struct {
			ID  string `json:"id"`
			Bot bool   `json:"bot"`
		} `json:"author"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&msgs); err != nil {
		return nil, afterID, err
	}
	newest := afterID
	var out []InboundMessage
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m.ID > newest {
			newest = m.ID
		}
		if m.Author.Bot || m.Author.ID == "" || m.ID == afterID {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(m.Content), "/") {
			out = append(out, InboundMessage{ID: m.ID, UserID: m.Author.ID, Text: m.Content})
		}
	}
	return out, newest, nil
}

// ListenSlack polls Slack in 2-way mode until ctx is cancelled.
func ListenSlack(ctx context.Context, b *Bot, d *Dispatcher) error {
	b.logf("listening for Slack 2-way commands on channel %s (Ctrl+C to stop).", b.G.Slack.ChannelID)
	cursor := fmt.Sprintf("%d.000000", time.Now().Unix())
	for ctx.Err() == nil {
		msgs, next, err := PollSlackMessages(ctx, d.HTTP, "", b.G.Slack.BotToken, b.G.Slack.ChannelID, cursor)
		if err != nil && ctx.Err() == nil {
			b.logf("slack poll: %v", err)
		} else {
			cursor = next
			for _, m := range msgs {
				if rep := HandlePlatformCommand(ctx, b, "slack", m.UserID, m.Text); rep.Text != "" {
					_ = d.SendSlackBot(ctx, "", Event{Kind: KindDigest, Body: rep.Text})
				}
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(4 * time.Second):
		}
	}
	return nil
}

// ListenDiscord polls Discord in 2-way mode until ctx is cancelled.
func ListenDiscord(ctx context.Context, b *Bot, d *Dispatcher) error {
	b.logf("listening for Discord 2-way commands on channel %s (Ctrl+C to stop).", b.G.Discord.ChannelID)
	cursor := ""
	// Seed cursor with latest message ID so we don't replay old history.
	if _, next, err := PollDiscordMessages(ctx, d.HTTP, "", b.G.Discord.BotToken, b.G.Discord.ChannelID, ""); err == nil {
		cursor = next
	}
	for ctx.Err() == nil {
		msgs, next, err := PollDiscordMessages(ctx, d.HTTP, "", b.G.Discord.BotToken, b.G.Discord.ChannelID, cursor)
		if err != nil && ctx.Err() == nil {
			b.logf("discord poll: %v", err)
		} else {
			cursor = next
			for _, m := range msgs {
				if rep := HandlePlatformCommand(ctx, b, "discord", m.UserID, m.Text); rep.Text != "" {
					_ = d.SendDiscordBot(ctx, "", Event{Kind: KindDigest, Body: rep.Text})
				}
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(4 * time.Second):
		}
	}
	return nil
}
