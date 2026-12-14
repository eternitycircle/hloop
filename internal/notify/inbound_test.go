package notify

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"hloop/internal/store"
)

func TestHandlePlatformCommandRBACAndPolicy(t *testing.T) {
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
			Slack: store.SlackCfg{Mode: "2-way", OwnerUserID: "U_ADMIN"},
			Roles: map[string]string{
				"slack:U_VIEWER":   store.RoleViewer,
				"slack:U_APPROVER": store.RoleApprover,
			},
		},
		Now:   func() time.Time { return time.Unix(1700000000, 0).UTC() },
		Spawn: func(exe string, args ...string) error { return nil },
	}

	// Stranger is silently ignored (empty reply).
	if r := HandlePlatformCommand(context.Background(), b, "slack", "U_STRANGER", "/status"); r.Text != "" {
		t.Fatalf("expected stranger to be ignored, got: %q", r.Text)
	}
	// Viewer can run /status, denied /add.
	if r := HandlePlatformCommand(context.Background(), b, "slack", "U_VIEWER", "/status"); !strings.Contains(r.Text, "proj:") {
		t.Fatalf("expected viewer /status to succeed, got: %q", r.Text)
	}
	if r := HandlePlatformCommand(context.Background(), b, "slack", "U_VIEWER", "/add new task"); !strings.Contains(r.Text, "Permission denied") {
		t.Fatalf("expected viewer /add to be denied, got: %q", r.Text)
	}
	// Approver can /add, denied /run.
	if r := HandlePlatformCommand(context.Background(), b, "slack", "U_APPROVER", "/add new task"); !strings.Contains(r.Text, "Proposed") {
		t.Fatalf("expected approver /add to succeed, got: %q", r.Text)
	}
	if r := HandlePlatformCommand(context.Background(), b, "slack", "U_APPROVER", "/run"); !strings.Contains(r.Text, "Permission denied") {
		t.Fatalf("expected approver /run to be denied, got: %q", r.Text)
	}
	// Admin can /run.
	if r := HandlePlatformCommand(context.Background(), b, "slack", "U_ADMIN", "/run"); !strings.Contains(r.Text, "Started a run") {
		t.Fatalf("expected admin /run to succeed, got: %q", r.Text)
	}
}

func TestPollSlackAndDiscordMessages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/conversations.history"):
			_, _ = w.Write([]byte(`{"ok":true,"messages":[{"ts":"1700000002.0","user":"U_ADMIN","text":"/status"},{"ts":"1700000001.0","bot_id":"B1","text":"bot reply"}]}`))
		case strings.HasPrefix(r.URL.Path, "/channels/C1/messages"):
			_, _ = w.Write([]byte(`[{"id":"200","content":"/tasks","author":{"id":"D_ADMIN","bot":false}},{"id":"199","content":"bot msg","author":{"id":"B1","bot":true}}]`))
		}
	}))
	defer srv.Close()

	sMsgs, sNext, err := PollSlackMessages(context.Background(), srv.Client(), srv.URL, "xoxb-t", "C1", "1700000000.0")
	if err != nil || len(sMsgs) != 1 || sMsgs[0].UserID != "U_ADMIN" || sMsgs[0].Text != "/status" || sNext != "1700000002.0" {
		t.Fatalf("PollSlackMessages: err=%v msgs=%+v next=%q", err, sMsgs, sNext)
	}

	dMsgs, dNext, err := PollDiscordMessages(context.Background(), srv.Client(), srv.URL, "disc-t", "C1", "198")
	if err != nil || len(dMsgs) != 1 || dMsgs[0].UserID != "D_ADMIN" || dMsgs[0].Text != "/tasks" || dNext != "200" {
		t.Fatalf("PollDiscordMessages: err=%v msgs=%+v next=%q", err, dMsgs, dNext)
	}
}
