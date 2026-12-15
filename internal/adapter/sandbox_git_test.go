package adapter

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"hloop/internal/store"
)

func TestWrapSandboxProtectsGitConfigAndHooks(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".git", "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "config"), []byte("[core]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// bwrap normal repo
	_, bArgs := WrapSandbox(store.SandboxCfg{Mode: "bwrap"}, repo, "sh", []string{"-c", "true"})
	bj := strings.Join(bArgs, " ")
	if !strings.Contains(bj, "--ro-bind-try "+filepath.Join(repo, ".git", "config")) ||
		!strings.Contains(bj, "--ro-bind-try "+filepath.Join(repo, ".git", "hooks")) {
		t.Fatalf("bwrap missing .git/config or .git/hooks ro-bind-try: %s", bj)
	}

	// docker normal repo
	_, dArgs := WrapSandbox(store.SandboxCfg{Mode: "docker", Image: "img"}, repo, "sh", []string{"-c", "true"})
	dj := strings.Join(dArgs, " ")
	if !strings.Contains(dj, filepath.Join(repo, ".git", "config")+":/workspace/.git/config:ro") ||
		!strings.Contains(dj, filepath.Join(repo, ".git", "hooks")+":/workspace/.git/hooks:ro") {
		t.Fatalf("docker missing .git/config or .git/hooks :ro mount: %s", dj)
	}

	// Worktree (.git file pointing to gitdir + commondir)
	wt := t.TempDir()
	realGitDir := filepath.Join(t.TempDir(), "wt-gitdir")
	commonDir := filepath.Join(t.TempDir(), "common-gitdir")
	_ = os.MkdirAll(filepath.Join(realGitDir, "hooks"), 0o755)
	_ = os.MkdirAll(filepath.Join(commonDir, "hooks"), 0o755)
	_ = os.WriteFile(filepath.Join(realGitDir, "config"), []byte("[core]\n"), 0o600)
	_ = os.WriteFile(filepath.Join(commonDir, "config"), []byte("[core]\n"), 0o600)
	_ = os.WriteFile(filepath.Join(realGitDir, "commondir"), []byte(commonDir+"\n"), 0o600)
	_ = os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+realGitDir+"\n"), 0o600)

	_, wtArgs := WrapSandbox(store.SandboxCfg{Mode: "bwrap"}, wt, "sh", []string{"-c", "true"})
	wtj := strings.Join(wtArgs, " ")
	for _, want := range []string{
		"--bind " + realGitDir + " " + realGitDir,
		"--bind " + commonDir + " " + commonDir,
		"--ro-bind-try " + filepath.Join(commonDir, "config"),
		"--ro-bind-try " + filepath.Join(commonDir, "hooks"),
	} {
		if !strings.Contains(wtj, want) {
			t.Fatalf("bwrap worktree missing %q: %s", want, wtj)
		}
	}
}

func TestRealBwrapProtectsGitWhileAllowingCommits(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bwrap is Linux-only")
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap not installed")
	}
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGit("init", "-q")
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v1\n"), 0o600)
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "init")

	script := `set -e
if echo x >> .git/config 2>/dev/null; then echo "FAIL_CFG"; exit 1; fi
if touch .git/hooks/pre-commit 2>/dev/null; then echo "FAIL_HOOK"; exit 1; fi
if mv .git/hooks .git/hooks.bak 2>/dev/null; then echo "FAIL_MV_HOOKS"; exit 1; fi
if mv .git .git.bak 2>/dev/null; then echo "FAIL_MV_GIT"; exit 1; fi
echo v2 > a.txt
git -c user.name=t -c user.email=t@t add -A
git -c user.name=t -c user.email=t@t commit -q -m "from-sandbox"
echo "SANDBOX_GIT_OK"
`
	bin, args := WrapSandbox(store.SandboxCfg{Mode: "bwrap"}, repo, "sh", []string{"-c", script})
	out, err := exec.Command(bin, args...).CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "Operation not permitted") || strings.Contains(string(out), "setting up uid map") {
			t.Skipf("bwrap user namespaces unavailable: %s", string(out))
		}
		t.Fatalf("bwrap git protection test failed: %v\n%s", err, string(out))
	}
	if !strings.Contains(string(out), "SANDBOX_GIT_OK") {
		t.Fatalf("expected SANDBOX_GIT_OK, got:\n%s", string(out))
	}
}
