package adapter

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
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

// baseSandboxEnv is the default environment variable allowlist passed into
// docker and bwrap sandboxes.
var baseSandboxEnv = []string{
	"PATH",
	"HOME",
	"TERM",
	"LANG",
	"HLOOP_AGENT",
	"HLOOP_PROJECT",
	"HLOOP_ROLE",
	"HLOOP_BIN",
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

func parseMountSpec(spec string) (hostPath, mode string, err error) {
	spec = strings.TrimSpace(spec)
	mode = "ro"
	hostPath = spec
	if strings.HasSuffix(spec, ":ro") {
		hostPath = strings.TrimSuffix(spec, ":ro")
		mode = "ro"
	} else if strings.HasSuffix(spec, ":rw") {
		hostPath = strings.TrimSuffix(spec, ":rw")
		mode = "rw"
	}
	if !filepath.IsAbs(hostPath) {
		return "", "", fmt.Errorf("sandbox mount %q must be an absolute path", spec)
	}
	return filepath.Clean(hostPath), mode, nil
}

func pathOverlaps(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	sep := string(os.PathSeparator)
	return strings.HasPrefix(ca, cb+sep) || strings.HasPrefix(cb, ca+sep)
}

// ValidateSandboxMounts validates extra mount entries ("/abs/path:ro" or
// "/abs/path:rw"). Refuses relative paths, missing paths, and any path that
// is, contains, or is inside store.ConfigHome(). Warns on ~/.ssh, ~/.aws, ~/.gnupg.
func ValidateSandboxMounts(mounts []string) (warnings []string, err error) {
	cfgHome, _ := filepath.Abs(store.ConfigHome())
	if resolved, rerr := filepath.EvalSymlinks(cfgHome); rerr == nil {
		cfgHome = resolved
	}
	userHome, _ := os.UserHomeDir()
	var sensitive []string
	if userHome != "" {
		for _, sub := range []string{".ssh", ".aws", ".gnupg"} {
			p := filepath.Join(userHome, sub)
			if resolved, rerr := filepath.EvalSymlinks(p); rerr == nil {
				p = resolved
			}
			sensitive = append(sensitive, p)
		}
	}
	for _, m := range mounts {
		hostPath, _, perr := parseMountSpec(m)
		if perr != nil {
			return warnings, perr
		}
		if _, serr := os.Stat(hostPath); serr != nil {
			return warnings, fmt.Errorf("sandbox mount %q does not exist: %w", hostPath, serr)
		}
		absHost, _ := filepath.Abs(hostPath)
		if resolved, rerr := filepath.EvalSymlinks(absHost); rerr == nil {
			absHost = resolved
		}
		if cfgHome != "" && pathOverlaps(absHost, cfgHome) {
			return warnings, fmt.Errorf("sandbox mount %q overlaps hloop config home (%s) and is refused", hostPath, cfgHome)
		}
		for _, s := range sensitive {
			if pathOverlaps(absHost, s) {
				warnings = append(warnings, fmt.Sprintf("sandbox mount %q exposes sensitive directory %s", hostPath, s))
			}
		}
	}
	return warnings, nil
}

func allowedEnvNames(extra []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range append(append([]string{}, baseSandboxEnv...), extra...) {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// WrapSandbox wraps a harness command in a hardened container or namespace
// sandbox when configured. Mode "" or "none" returns bin and args unchanged.
func WrapSandbox(sb store.SandboxCfg, dir, bin string, args []string) (string, []string) {
	mode := strings.ToLower(strings.TrimSpace(sb.Mode))
	absDir, err := filepath.Abs(dir)
	if err == nil {
		dir = absDir
	}
	envNames := allowedEnvNames(sb.Env)

	switch mode {
	case "docker":
		img := strings.TrimSpace(sb.Image)
		if img == "" {
			img = "hloop-sandbox:latest"
		}
		w := []string{
			"run", "--rm", "-i",
			"--init",
			"--cap-drop", "ALL",
			"--security-opt", "no-new-privileges",
			"--read-only",
			"--tmpfs", "/tmp",
			"--pids-limit", "256",
		}
		if runtime.GOOS != "windows" {
			w = append(w, "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()))
		}
		w = append(w, "-v", dir+":/workspace", "-w", "/workspace")
		if hbin := strings.TrimSpace(os.Getenv("HLOOP_BIN")); hbin != "" && runtime.GOOS == "linux" {
			if _, err := os.Stat(hbin); err == nil {
				w = append(w, "-v", hbin+":/usr/local/bin/hloop:ro")
			}
		}
		for _, m := range sb.Mounts {
			if hp, mm, err := parseMountSpec(m); err == nil {
				w = append(w, "-v", hp+":"+hp+":"+mm)
			}
		}
		if net := strings.TrimSpace(sb.Network); net != "" {
			w = append(w, "--network", net)
		}
		for _, k := range envNames {
			if _, ok := os.LookupEnv(k); ok {
				w = append(w, "-e", k)
			}
		}
		w = append(w, img, bin)
		w = append(w, args...)
		return "docker", w

	case "bwrap":
		w := []string{
			"--ro-bind", "/usr", "/usr",
			"--ro-bind", "/bin", "/bin",
			"--ro-bind", "/lib", "/lib",
			"--ro-bind-try", "/lib64", "/lib64",
			"--ro-bind-try", "/sbin", "/sbin",
			"--ro-bind", "/etc", "/etc",
			"--proc", "/proc",
			"--dev", "/dev",
			"--tmpfs", "/tmp",
			"--bind", dir, dir,
			"--chdir", dir,
			"--new-session",
			"--unshare-pid",
			"--unshare-ipc",
			"--unshare-uts",
			"--die-with-parent",
			"--clearenv",
		}
		if hbin := strings.TrimSpace(os.Getenv("HLOOP_BIN")); hbin != "" {
			if _, err := os.Stat(hbin); err == nil {
				w = append(w, "--ro-bind", hbin, hbin)
			}
		}
		for _, m := range sb.Mounts {
			if hp, mm, err := parseMountSpec(m); err == nil {
				if mm == "rw" {
					w = append(w, "--bind", hp, hp)
				} else {
					w = append(w, "--ro-bind", hp, hp)
				}
			}
		}
		if strings.EqualFold(strings.TrimSpace(sb.Network), "none") {
			w = append(w, "--unshare-net")
		}
		for _, k := range envNames {
			if v, ok := os.LookupEnv(k); ok {
				w = append(w, "--setenv", k, v)
			}
		}
		w = append(w, bin)
		w = append(w, args...)
		return "bwrap", w

	default:
		return bin, args
	}
}
