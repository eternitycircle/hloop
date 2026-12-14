package adapter

import (
	"path/filepath"
	"strings"

	"hloop/internal/store"
)

// sensitiveEnvPrefixes are environment variable prefixes stripped from agent
// subprocesses so an AI turn cannot exfiltrate hloop notification/2FA secrets.
var sensitiveEnvPrefixes = []string{
	"HLOOP_TELEGRAM_",
	"HLOOP_SLACK_",
	"HLOOP_DISCORD_",
	"HLOOP_TEAMS_",
	"HLOOP_WEBHOOK_",
	"HLOOP_TOTP_",
	"HLOOP_NTFY_",
}

// SanitizeAgentEnv returns a copy of env with hloop notification and 2FA
// secret variables removed.
func SanitizeAgentEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		up := strings.ToUpper(k)
		strip := false
		for _, p := range sensitiveEnvPrefixes {
			if strings.HasPrefix(up, p) {
				strip = true
				break
			}
		}
		if !strip {
			out = append(out, kv)
		}
	}
	return out
}

// WrapSandbox wraps a harness command in a container or namespace sandbox
// when configured. Mode "" or "none" returns bin and args unchanged.
func WrapSandbox(sb store.SandboxCfg, dir, bin string, args []string) (string, []string) {
	mode := strings.ToLower(strings.TrimSpace(sb.Mode))
	absDir, err := filepath.Abs(dir)
	if err == nil {
		dir = absDir
	}
	switch mode {
	case "docker":
		img := strings.TrimSpace(sb.Image)
		if img == "" {
			img = "hloop-sandbox:latest"
		}
		w := []string{"run", "--rm", "-i", "-v", dir + ":/workspace", "-w", "/workspace"}
		if net := strings.TrimSpace(sb.Network); net != "" {
			w = append(w, "--network", net)
		}
		w = append(w, img, bin)
		w = append(w, args...)
		return "docker", w
	case "bwrap":
		w := []string{
			"--ro-bind", "/usr", "/usr",
			"--ro-bind", "/bin", "/bin",
			"--ro-bind", "/lib", "/lib",
			"--ro-bind", "/etc", "/etc",
			"--bind", dir, dir,
			"--chdir", dir,
			"--unshare-pid",
			"--die-with-parent",
		}
		if strings.EqualFold(strings.TrimSpace(sb.Network), "none") {
			w = append(w, "--unshare-net")
		}
		w = append(w, bin)
		w = append(w, args...)
		return "bwrap", w
	default:
		return bin, args
	}
}
