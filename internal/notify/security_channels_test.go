package notify

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hloop/internal/store"
)

func TestSlackDiscordTeamsAndSignedWebhook(t *testing.T) {
	var slackBody, discordBody, teamsBody, webhookBody, webhookSig string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/slack":
			slackBody = string(b)
		case "/discord":
			discordBody = string(b)
		case "/teams":
			teamsBody = string(b)
		case "/webhook":
			webhookBody = string(b)
			webhookSig = r.Header.Get("X-Hloop-Signature-256")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("TEST_HLOOP_WH_SECRET", "topsecret-signing-key")

	d := &Dispatcher{
		G: store.Global{
			NoDesktop: true,
			Slack:     store.SlackCfg{WebhookURL: srv.URL + "/slack"},
			Discord:   store.DiscordCfg{WebhookURL: srv.URL + "/discord"},
			Teams:     store.TeamsCfg{WebhookURL: srv.URL + "/teams"},
			Webhook:   store.WebhookCfg{URL: srv.URL + "/webhook", Secret: "env:TEST_HLOOP_WH_SECRET"},
		},
		HTTP: srv.Client(),
	}

	ev := Event{Kind: KindBlocker, Title: "Need approval", Body: "Approve T1", Project: "hloop", Ref: "B1"}
	d.Send(ev)

	if !strings.Contains(slackBody, "Need approval") {
		t.Fatalf("slack body missing title: %s", slackBody)
	}
	if !strings.Contains(discordBody, "Need approval") {
		t.Fatalf("discord body missing title: %s", discordBody)
	}
	if !strings.Contains(teamsBody, "MessageCard") || !strings.Contains(teamsBody, "Need approval") {
		t.Fatalf("teams body invalid: %s", teamsBody)
	}
	mac := hmac.New(sha256.New, []byte("topsecret-signing-key"))
	mac.Write([]byte(webhookBody))
	wantSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if webhookSig != wantSig {
		t.Fatalf("webhook signature mismatch: got %q, want %q", webhookSig, wantSig)
	}
}

func TestCorporateChannelPolicy(t *testing.T) {
	g := store.Global{
		Slack:    store.SlackCfg{WebhookURL: "https://example.invalid/slack"},
		Telegram: store.TelegramCfg{Token: "tok", ChatID: 1},
		Teams:    store.TeamsCfg{WebhookURL: "https://example.invalid/teams"},
		Policy:   store.NotifyPolicy{DisabledChannels: []string{"telegram"}},
	}
	d := &Dispatcher{G: g}
	ch := strings.Join(d.Channels(), ",")
	if strings.Contains(ch, "telegram") || !strings.Contains(ch, "slack") || !strings.Contains(ch, "teams") {
		t.Fatalf("unexpected channels with disabled telegram: %s", ch)
	}

	// Corporate env lockdown: only Slack allowed.
	t.Setenv("HLOOP_ALLOWED_CHANNELS", "slack")
	ch2 := strings.Join(d.Channels(), ",")
	if ch2 != "slack" {
		t.Fatalf("expected only slack under HLOOP_ALLOWED_CHANNELS, got %q", ch2)
	}
}

func TestTOTPGenerationVerificationAndBotStepUp(t *testing.T) {
	sec, err := GenerateTOTPSecret()
	if err != nil || len(sec) < 16 {
		t.Fatalf("GenerateTOTPSecret: %v (%q)", err, sec)
	}
	now := time.Unix(1700000000, 0).UTC()
	code, err := TOTPCode(sec, now)
	if err != nil || len(code) != 6 {
		t.Fatalf("TOTPCode: %v (%q)", err, code)
	}
	if !VerifyTOTP(sec, code, now) {
		t.Fatalf("VerifyTOTP failed for valid code")
	}
	if VerifyTOTP(sec, "000000", now) && code != "000000" {
		t.Fatalf("VerifyTOTP accepted wrong code")
	}

	// Wire a Bot with TOTP enabled and verify high-impact commands require /unlock.
	home := t.TempDir()
	t.Setenv("HLOOP_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(projDir, ".loop"), 0o750); err != nil {
		t.Fatal(err)
	}
	p := store.Project{Root: projDir}
	if err := p.SaveConfig(store.DefaultConfig("proj", "agy")); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Register("proj", projDir); err != nil {
		t.Fatal(err)
	}

	b := &Bot{
		G: store.Global{
			Telegram: store.TelegramCfg{UserID: 42, ChatID: 42},
			TOTP:     store.TOTPCfg{Enabled: true, Secret: sec, WindowMinutes: 15},
		},
		Now:   func() time.Time { return now },
		Spawn: func(exe string, args ...string) error { return nil },
	}

	// Read-only /status works without unlock.
	if r := b.Exec(context.Background(), "/status", nil); !strings.Contains(r.Text, "proj:") {
		t.Fatalf("expected /status to work without unlock, got: %s", r.Text)
	}
	// High-impact /run is blocked until /unlock.
	if r := b.Exec(context.Background(), "/run", nil); !strings.Contains(r.Text, "2FA required") {
		t.Fatalf("expected /run to require 2FA, got: %s", r.Text)
	}
	// Unlock with valid TOTP code.
	if r := b.Exec(context.Background(), "/unlock "+code, nil); !strings.Contains(r.Text, "Unlocked") {
		t.Fatalf("expected /unlock to succeed, got: %s", r.Text)
	}
	// Now /run succeeds and audit.jsonl is written.
	if r := b.Exec(context.Background(), "/run", nil); !strings.Contains(r.Text, "Started a run") {
		t.Fatalf("expected /run to succeed after unlock, got: %s", r.Text)
	}
	auditBytes, err := os.ReadFile(p.Path("audit.jsonl"))
	if err != nil || !strings.Contains(string(auditBytes), `"remote.run"`) {
		t.Fatalf("expected audit.jsonl to record remote.run: %v (%s)", err, string(auditBytes))
	}
}

func TestTOTPBruteForceLockout(t *testing.T) {
	sec, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0).UTC()
	validCode, _ := TOTPCode(sec, now)
	wrongCode := "999999"
	if validCode == wrongCode {
		wrongCode = "888888"
	}

	home := t.TempDir()
	t.Setenv("HLOOP_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	b := &Bot{
		G: store.Global{
			Telegram: store.TelegramCfg{UserID: 42, ChatID: 42},
			TOTP:     store.TOTPCfg{Enabled: true, Secret: sec, WindowMinutes: 15},
		},
		Now: func() time.Time { return now },
	}

	for i := 0; i < 4; i++ {
		if r := b.Exec(context.Background(), "/unlock "+wrongCode, nil); !strings.Contains(r.Text, "Invalid 2FA code") {
			t.Fatalf("attempt %d: unexpected reply: %s", i+1, r.Text)
		}
	}
	// 5th failure triggers 15-minute lockout.
	if r := b.Exec(context.Background(), "/unlock "+wrongCode, nil); !strings.Contains(r.Text, "locked for 15 minutes") {
		t.Fatalf("5th failure should trigger lockout, got: %s", r.Text)
	}
	// Even a valid code is rejected during the lockout window.
	if r := b.Exec(context.Background(), "/unlock "+validCode, nil); !strings.Contains(r.Text, "Locked out") {
		t.Fatalf("valid code should be rejected during lockout, got: %s", r.Text)
	}
}
