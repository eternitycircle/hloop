package engine

import (
	"os/exec"

	"hloop/internal/store"
)

// GitCommand builds a hardened git command (see store.GitCommand).
func GitCommand(dir string, args ...string) *exec.Cmd {
	return store.GitCommand(dir, args...)
}
