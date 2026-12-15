package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hloop/internal/engine"
	"hloop/internal/store"
)

func TestUIDNSRebindingAndNonLoopbackRejected(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	_ = os.MkdirAll(filepath.Join(dir, ".loop"), 0o750)
	p := store.Project{Root: dir}
	_ = p.SaveConfig(store.DefaultConfig("proj", "agy"))

	h := uiHandler(p, "proj")

	// Malicious Host header (DNS rebinding) must get 403.
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Host = "evil.example.com"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on non-loopback Host header, got %d", rr.Code)
	}

	// Valid loopback Host header passes with security headers.
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.Host = "127.0.0.1:8788"
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("expected 200 on loopback Host, got %d", rr2.Code)
	}
	if rr2.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options: nosniff")
	}
	if !strings.Contains(rr2.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("missing frame-ancestors 'none' in CSP")
	}

	// Non-loopback --listen rejected by cmdUI.
	if err := cmdUI([]string{"--listen", "0.0.0.0:8788"}); err == nil {
		t.Fatal("expected cmdUI to reject non-loopback --listen")
	}
}

func TestGitHubImportValidationProposedAndDedup(t *testing.T) {
	if err := validateGitHubImportOpts(0, ""); err == nil {
		t.Fatal("expected --limit 0 to be rejected")
	}
	if err := validateGitHubImportOpts(10, "--exec=evil"); err == nil {
		t.Fatal("expected leading-dash --label to be rejected")
	}

	dir := filepath.Join(t.TempDir(), "proj")
	_ = os.MkdirAll(filepath.Join(dir, ".loop"), 0o750)
	p := store.Project{Root: dir}
	cfg := store.DefaultConfig("proj", "agy")
	cfg.RemoteTasks = "auto" // even under auto, GitHub issues MUST stay TaskProposed
	cfg.GitHub.TrustedAuthors = []string{"maintainer"}
	_ = p.SaveConfig(cfg)

	issues := []ghIssue{
		{Number: 7, Title: "Fix\x00 crash", Body: strings.Repeat("a", 4100), URL: "https://github.com/o/r/issues/7", Author: ghAuthor{Login: "maintainer"}},
		{Number: 8, Title: "Stranger issue", Body: "evil", URL: "https://github.com/o/r/issues/8", Author: ghAuthor{Login: "stranger"}},
	}
	n1, skipped, err := importGitHubIssues(p, cfg, issues, ghImportOpts{})
	if err != nil || n1 != 1 || skipped != 1 {
		t.Fatalf("first import: n=%d skipped=%d err=%v", n1, skipped, err)
	}
	l, _ := store.LoadLedger(p)
	if len(l.Tasks) != 1 || l.Tasks[0].Status != store.TaskProposed {
		t.Fatalf("expected TaskProposed even under remote_tasks=auto, got %+v", l.Tasks)
	}
	if strings.Contains(l.Tasks[0].Title, "\x00") || !strings.Contains(l.Tasks[0].Detail, "[truncated]") {
		t.Fatalf("expected NUL stripped and body truncated: title=%q detail_len=%d", l.Tasks[0].Title, len(l.Tasks[0].Detail))
	}
	// Re-importing same issue URL must deduplicate (0 added); --all-authors imports #8 with untrusted marker.
	n2, _, err := importGitHubIssues(p, cfg, issues, ghImportOpts{AllAuthors: true})
	if err != nil || n2 != 1 {
		t.Fatalf("expected 1 new untrusted issue (0 dupes), got n=%d err=%v", n2, err)
	}
	l2, _ := store.LoadLedger(p)
	if !strings.HasPrefix(l2.Tasks[1].Detail, "[untrusted author: stranger]") {
		t.Fatalf("expected untrusted author marker, got: %q", l2.Tasks[1].Detail)
	}
}

func TestMCPErrorHandlingAndInputSchema(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	_ = os.MkdirAll(filepath.Join(dir, ".loop"), 0o750)
	p := store.Project{Root: dir}
	_ = p.SaveConfig(store.DefaultConfig("proj", "agy"))

	in := strings.NewReader(
		"{bad json\n" +
			`{"jsonrpc":"2.0","id":1,"method":"unknown/method"}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n",
	)
	var out bytes.Buffer
	if err := serveMCP(p, "proj", in, &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "-32700") || !strings.Contains(s, "-32601") || !strings.Contains(s, `"inputSchema"`) {
		t.Fatalf("unexpected MCP responses:\n%s", s)
	}
}

func TestRemoveWorktreeContainmentAndDoctorFixAgentBlocked(t *testing.T) {
	repo := t.TempDir()
	if err := engine.RemoveWorktree(repo, filepath.Join(repo, "outside")); err == nil {
		t.Fatal("expected RemoveWorktree to refuse path outside .loop/worktrees/")
	}
	if err := engine.RemoveWorktree(repo, "-rf"); err == nil {
		t.Fatal("expected RemoveWorktree to refuse leading-dash path")
	}

	t.Setenv("HLOOP_AGENT", "builder")
	if err := cmdDoctor([]string{"--fix"}); err == nil {
		t.Fatal("expected doctor --fix to be refused when HLOOP_AGENT is set")
	}
}
