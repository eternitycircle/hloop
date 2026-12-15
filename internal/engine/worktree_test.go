package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestCreateAndRemoveWorktree(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit("add", "-A")
	runGit("commit", "-q", "-m", "init")

	// Invalid ID with path traversal must be rejected.
	if _, _, err := CreateWorktree(repo, "../escape"); err == nil {
		t.Fatal("expected path traversal ID to be rejected")
	}

	wt, branch, err := CreateWorktree(repo, "T42")
	if err != nil {
		t.Fatalf("CreateWorktree: %v", err)
	}
	if branch != "hloop/t42" {
		t.Fatalf("unexpected branch %q", branch)
	}
	if _, err := os.Stat(filepath.Join(wt, "README.md")); err != nil {
		t.Fatalf("worktree missing README.md: %v", err)
	}
	if err := RemoveWorktree(repo, wt); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("expected worktree to be removed")
	}
}
