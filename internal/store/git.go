package store

import (
	"os"
	"os/exec"
	"strings"
)

// GitCommand builds an *exec.Cmd for git hardened against malicious repository
// config (core.fsmonitor, core.hooksPath, protocol.ext, external diff/textconv
// drivers, and interactive prompts). Every non-test git invocation in hloop
// must go through this helper.
func GitCommand(dir string, args ...string) *exec.Cmd {
	hardened := make([]string, 0, len(args)+10)
	hardened = append(hardened,
		"-c", "core.fsmonitor=false",
		"-c", "core.hooksPath="+os.DevNull,
		"-c", "protocol.ext.allow=never",
	)
	hasP := false
	for _, a := range args {
		if a == "-p" || a == "--patch" {
			hasP = true
			break
		}
	}
	injectedDiffFlags := false
	for _, a := range args {
		hardened = append(hardened, a)
		if !injectedDiffFlags && (a == "diff" || a == "show" || (a == "log" && hasP)) {
			hardened = append(hardened, "--no-ext-diff", "--no-textconv")
			injectedDiffFlags = true
		}
	}
	// #nosec G204 -- fixed "git" binary, argv-only, hardened config flags
	cmd := exec.Command("git", hardened...)
	if dir != "" {
		cmd.Dir = dir
	}
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_OPTIONAL_LOCKS=") ||
			strings.HasPrefix(kv, "GIT_TERMINAL_PROMPT=") ||
			strings.HasPrefix(kv, "GIT_CONFIG_NOSYSTEM=") {
			continue
		}
		env = append(env, kv)
	}
	cmd.Env = append(env,
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_NOSYSTEM=1",
	)
	return cmd
}
