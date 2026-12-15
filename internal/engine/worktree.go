package engine

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"hloop/internal/store"
)

var safeWorktreeID = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// CreateWorktree creates an isolated git worktree under .loop/worktrees/<taskID>
// on branch hloop/<taskID> so parallel agents can work without colliding.
func CreateWorktree(repoRoot, taskID string) (wtPath, branch string, err error) {
	id := strings.TrimSpace(taskID)
	if !safeWorktreeID.MatchString(id) || strings.Contains(id, "..") {
		return "", "", fmt.Errorf("invalid worktree task ID %q", taskID)
	}
	base := filepath.Join(repoRoot, store.DirName, "worktrees")
	if err := os.MkdirAll(base, 0o750); err != nil {
		return "", "", err
	}
	wtPath = filepath.Join(base, id)
	branch = "hloop/" + strings.ToLower(id)
	out, err := exec.Command("git", "-C", repoRoot, "worktree", "add", "-b", branch, wtPath).CombinedOutput()
	if err != nil {
		return "", "", fmt.Errorf("git worktree add: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return wtPath, branch, nil
}

// RemoveWorktree removes an isolated git worktree created by CreateWorktree.
func RemoveWorktree(repoRoot, wtPath string) error {
	out, err := exec.Command("git", "-C", repoRoot, "worktree", "remove", "--force", wtPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree remove: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
