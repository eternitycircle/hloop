package notify

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hloop/internal/store"
)

func TestTOTPNoteGatedAndReplayRejected(t *testing.T) {
	sec, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000000, 0).UTC()
	curNow := now

	home := t.TempDir()
	t.Setenv("HLOOP_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	projDir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(projDir, ".loop"), 0o750); err != nil {
		t.Fatal(err)
	}
	p := store.Project{Root: projDir}
	cfg := store.DefaultConfig("proj", "agy")
	cfg.RemoteTasks = "approve"
	if err := p.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Register("proj", projDir); err != nil {
		t.Fatal(err)
	}

	b := &Bot{
		G: store.Global{
			Telegram: store.TelegramCfg{UserID: 42, ChatID: 42},
			Slack:    store.SlackCfg{Mode: "2-way", OwnerUserID: "U_ADMIN"},
			TOTP:     store.TOTPCfg{Enabled: true, Secret: sec, WindowMinutes: 15},
		},
		Now:   func() time.Time { return curNow },
		Spawn: func(exe string, args ...string) error { return nil },
	}

	// /note denied while locked (remote_tasks=approve).
	if r := b.Exec(context.Background(), "/note hello", nil); !strings.Contains(r.Text, "2FA required") {
		t.Fatalf("expected /note to require 2FA (approve), got: %s", r.Text)
	}

	// /note denied while locked (remote_tasks=auto).
	cfg.RemoteTasks = "auto"
	if err := p.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if r := b.Exec(context.Background(), "/note hello", nil); !strings.Contains(r.Text, "2FA required") {
		t.Fatalf("expected /note to require 2FA (auto), got: %s", r.Text)
	}

	// Slack path (HandlePlatformCommand -> Bot.Exec) also enforces /note 2FA.
	if r := HandlePlatformCommand(context.Background(), b, "slack", "U_ADMIN", "/note via slack"); !strings.Contains(r.Text, "2FA required") {
		t.Fatalf("expected Slack /note to require 2FA, got: %s", r.Text)
	}

	// First /unlock with valid code succeeds.
	code1, err := TOTPCode(sec, curNow)
	if err != nil {
		t.Fatal(err)
	}
	if r := b.Exec(context.Background(), "/unlock "+code1, nil); !strings.Contains(r.Text, "Unlocked") {
		t.Fatalf("first /unlock failed: %s", r.Text)
	}

	// /note now succeeds.
	if r := b.Exec(context.Background(), "/note hello", nil); !strings.Contains(r.Text, "Noted") {
		t.Fatalf("expected /note to succeed after unlock, got: %s", r.Text)
	}

	// Replaying the exact same code1 must be rejected!
	if r := b.Exec(context.Background(), "/unlock "+code1, nil); !strings.Contains(r.Text, "Invalid 2FA code") {
		t.Fatalf("expected replayed TOTP code to be rejected, got: %s", r.Text)
	}

	// Advance 30s to the next TOTP step -> new code succeeds.
	curNow = curNow.Add(30 * time.Second)
	code2, err := TOTPCode(sec, curNow)
	if err != nil {
		t.Fatal(err)
	}
	if r := b.Exec(context.Background(), "/unlock "+code2, nil); !strings.Contains(r.Text, "Unlocked") {
		t.Fatalf("next-step /unlock failed: %s", r.Text)
	}

	// Five replayed attempts trigger the 15-minute lockout.
	for i := 0; i < 4; i++ {
		if r := b.Exec(context.Background(), "/unlock "+code2, nil); !strings.Contains(r.Text, "Invalid 2FA code") {
			t.Fatalf("replay %d: unexpected reply: %s", i+1, r.Text)
		}
	}
	if r := b.Exec(context.Background(), "/unlock "+code2, nil); !strings.Contains(r.Text, "locked for 15 minutes") {
		t.Fatalf("5th replay should trigger lockout, got: %s", r.Text)
	}
}
