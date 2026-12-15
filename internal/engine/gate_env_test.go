package engine

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"hloop/internal/store"
)

func TestRunGateScrubsSecretsFromEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX env command test")
	}
	t.Setenv("HLOOP_TELEGRAM_BOT_TOKEN", "tg-secret-123")
	t.Setenv("HLOOP_TOTP_SECRET", "totp-secret-456")
	t.Setenv("HLOOP_SLACK_WEBHOOK", "slack-secret-789")
	t.Setenv("HLOOP_DISCORD_TOKEN", "discord-secret-012")
	t.Setenv("HLOOP_RELAY_TOKEN", "relay-secret-345")

	res := RunGate(context.Background(), store.Gate{
		Name: "env-check",
		Run:  []string{"sh", "-c", `printf "PATH=%s\nHOME=%s\n" "$PATH" "$HOME"; env | grep ^HLOOP_ || true`},
	}, t.TempDir(), "worktree", nil)
	if !res.OK {
		t.Fatalf("gate failed: %+v", res)
	}
	for _, secret := range []string{"tg-secret-123", "totp-secret-456", "slack-secret-789", "discord-secret-012", "relay-secret-345"} {
		if strings.Contains(res.Tail, secret) {
			t.Fatalf("gate env leaked secret %q", secret)
		}
	}
	if !strings.Contains(res.Tail, "PATH=") || !strings.Contains(res.Tail, "HOME=") {
		t.Fatalf("gate env missing PATH or HOME: %s", res.Tail)
	}
}
