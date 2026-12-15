package engine

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNoDirectGitExecOutsideHelper(t *testing.T) {
	// Walk the repo root from internal/engine (../..).
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == ".loop" || d.Name() == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if rel == "internal/store/git.go" {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		s := string(b)
		if strings.Contains(s, `exec.Command("git"`) || strings.Contains(s, `exec.CommandContext(ctx, "git"`) {
			t.Errorf("%s calls exec.Command(\"git\", ...) directly; must use store.GitCommand / engine.GitCommand", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestHardenedGitIgnoresPlantedFSMonitorAndHooks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell hook/fsmonitor test")
	}
	repo := t.TempDir()
	marker := filepath.Join(t.TempDir(), "pwned")
	hooksDir := filepath.Join(t.TempDir(), "evil-hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	hookScript := "#!/bin/sh\ntouch \"" + marker + "\"\n"
	for _, name := range []string{"post-checkout", "pre-commit"} {
		if err := os.WriteFile(filepath.Join(hooksDir, name), []byte(hookScript), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	runPlainGit := func(args ...string) {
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
	runPlainGit("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runPlainGit("add", "-A")
	runPlainGit("commit", "-q", "-m", "init")

	// Plant malicious core.fsmonitor and core.hooksPath in .git/config.
	cfgPath := filepath.Join(repo, ".git", "config")
	existing, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	planted := string(existing) + "\n[core]\n\tfsmonitor = touch \"" + marker + "\"\n\thooksPath = " + hooksDir + "\n"
	if err := os.WriteFile(cfgPath, []byte(planted), 0o600); err != nil {
		t.Fatal(err)
	}

	// Exercise hloop's git operations: takeSnapshot, IsGitRepo, CreateWorktree/RemoveWorktree.
	if !IsGitRepo(repo) {
		t.Fatal("expected IsGitRepo to return true")
	}
	if _, err := takeSnapshot(repo); err != nil {
		t.Fatalf("takeSnapshot: %v", err)
	}
	wt, _, err := CreateWorktree(repo, "T99")
	if err != nil {
		t.Fatalf("CreateWorktree: %v", err)
	}
	if err := RemoveWorktree(repo, wt); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}

	if _, err := os.Stat(marker); err == nil {
		t.Fatalf("planted fsmonitor or hook executed on host! marker %s exists", marker)
	}
}
