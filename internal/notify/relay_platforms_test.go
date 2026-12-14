package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"hloop/internal/store"
)

func TestSlackDiscordTeamsPlatformAPIs(t *testing.T) {
	if u := SlackManifestURL(); !strings.Contains(u, "https://api.slack.com/apps?new_app=1&manifest_json=") {
		t.Fatalf("unexpected SlackManifestURL: %s", u)
	}

	var slackPosted, discordPosted, teamsPosted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/conversations.list"):
			_, _ = w.Write([]byte(`{"ok":true,"channels":[{"id":"C123","name":"eng-alerts"}]}`))
		case r.URL.Path == "/chat.postMessage":
			slackPosted = strings.HasPrefix(r.Header.Get("Authorization"), "Bearer xoxb-")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case r.URL.Path == "/channels/D999/messages":
			discordPosted = strings.HasPrefix(r.Header.Get("Authorization"), "Bot disc-tok")
			w.WriteHeader(http.StatusOK)
		case strings.Contains(r.URL.Path, "/oauth2/v2.0/devicecode"):
			_, _ = w.Write([]byte(`{"device_code":"dev1","user_code":"ABCD-1234","verification_uri":"https://microsoft.com/devicelogin","expires_in":900,"interval":5}`))
		case r.URL.Path == "/teams/T1/channels/C1/messages":
			teamsPosted = strings.HasPrefix(r.Header.Get("Authorization"), "Bearer graph-tok")
			w.WriteHeader(http.StatusCreated)
		}
	}))
	defer srv.Close()

	chans, err := SlackListChannels(context.Background(), srv.Client(), srv.URL, "xoxb-test")
	if err != nil || len(chans) != 1 || chans[0].ID != "C123" {
		t.Fatalf("SlackListChannels: %v %+v", err, chans)
	}

	dc, err := TeamsStartDeviceCode(context.Background(), srv.Client(), srv.URL, "common", "client-123")
	if err != nil || dc.UserCode != "ABCD-1234" {
		t.Fatalf("TeamsStartDeviceCode: %v %+v", err, dc)
	}

	d := &Dispatcher{
		G: store.Global{
			Slack:   store.SlackCfg{BotToken: "xoxb-test", ChannelID: "C123"},
			Discord: store.DiscordCfg{BotToken: "disc-tok", ChannelID: "D999"},
			Teams:   store.TeamsCfg{AccessToken: "graph-tok", TeamID: "T1", ChannelID: "C1"},
		},
		HTTP: srv.Client(),
	}
	ev := Event{Kind: KindComplete, Title: "Done", Body: "All tests pass"}
	if err := d.SendSlackBot(context.Background(), srv.URL, ev); err != nil || !slackPosted {
		t.Fatalf("SendSlackBot failed: %v posted=%v", err, slackPosted)
	}
	if err := d.SendDiscordBot(context.Background(), srv.URL, ev); err != nil || !discordPosted {
		t.Fatalf("SendDiscordBot failed: %v posted=%v", err, discordPosted)
	}
	if err := d.SendTeamsGraph(context.Background(), srv.URL, ev); err != nil || !teamsPosted {
		t.Fatalf("SendTeamsGraph failed: %v posted=%v", err, teamsPosted)
	}
}

func TestRelayRoutesByImmutableUserID(t *testing.T) {
	rs := NewRelayServer("relay-secret")
	srv := httptest.NewServer(rs.Handler())
	defer srv.Close()

	// Start Alice's outbound polling client.
	alice := &RelayClient{
		BaseURL: srv.URL,
		Token:   "relay-secret",
		UserID:  "slack:U_ALICE",
		HTTP:    srv.Client(),
		Handler: func(ctx context.Context, req RelayRequest) string {
			return "alice-hloop: " + req.Text
		},
	}
	done := make(chan error, 1)
	go func() {
		_, err := alice.PollOnce(context.Background())
		done <- err
	}()

	// Inbound command addressed to Alice.
	body, _ := json.Marshal(RelayRequest{UserID: "slack:U_ALICE", Channel: "slack", Text: "/status"})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/v1/inbound", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer relay-secret")
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("inbound request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	var rr RelayResponse
	if err := json.NewDecoder(resp.Body).Decode(&rr); err != nil {
		t.Fatal(err)
	}
	if rr.Text != "alice-hloop: /status" {
		t.Fatalf("unexpected relay reply: %q", rr.Text)
	}
	if err := <-done; err != nil {
		t.Fatalf("alice PollOnce error: %v", err)
	}
}

func TestRelayPerUserTokenPreventsImpersonation(t *testing.T) {
	rs := NewRelayServer("inbound-secret")
	rs.UserTokens = map[string]string{
		"slack:U_ALICE": "alice-token",
		"slack:U_BOB":   "bob-token",
	}
	srv := httptest.NewServer(rs.Handler())
	defer srv.Close()

	// Bob tries to poll Alice's queue using Bob's token -> must be 401 Unauthorized.
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/poll?user=slack:U_ALICE", nil)
	req.Header.Set("Authorization", "Bearer bob-token")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when Bob polls Alice's queue, got %d", resp.StatusCode)
	}
}

func TestWebhookErrorsScrubSecretURL(t *testing.T) {
	secretURL := "http://127.0.0.1:1/hooks/SUPER_SECRET_TOKEN"
	d := &Dispatcher{
		G: store.Global{Slack: store.SlackCfg{WebhookURL: secretURL}},
	}
	err := d.SendSlack(Event{Kind: KindError, Title: "test"})
	if err == nil {
		t.Fatal("expected network error")
	}
	if strings.Contains(err.Error(), "SUPER_SECRET_TOKEN") {
		t.Fatalf("webhook secret leaked in error: %v", err)
	}
}
