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

func TestSanitizeAgentEnvStripsSecrets(t *testing.T) {
	in := []string{
		"PATH=/usr/bin",
		"HOME=/home/user",
		"HLOOP_TELEGRAM_TOKEN=secret1",
		"HLOOP_SLACK_WEBHOOK=secret2",
		"HLOOP_WEBHOOK_SECRET=secret3",
		"HLOOP_TOTP_SECRET=secret4",
		"HLOOP_PROJECT=/tmp/proj",
	}
	out := SanitizeAgentEnv(in)
	joined := strings.Join(out, "\n")
	for _, forbidden := range []string{"secret1", "secret2", "secret3", "secret4"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("SanitizeAgentEnv leaked %s: %s", forbidden, joined)
		}
	}
	if !strings.Contains(joined, "PATH=/usr/bin") || !strings.Contains(joined, "HLOOP_PROJECT=/tmp/proj") {
		t.Fatalf("SanitizeAgentEnv dropped non-secret vars: %s", joined)
	}
}

func TestWrapSandboxDockerAndBwrapHardenedFlags(t *testing.T) {
	t.Setenv("MY_CUSTOM_VAR", "val123")
	extraDir := t.TempDir()

	sbDocker := store.SandboxCfg{
		Mode:    "docker",
		Image:   "my-img",
		Network: "none",
		Env:     []string{"MY_CUSTOM_VAR"},
		Mounts:  []string{extraDir + ":ro"},
	}
	bin, args := WrapSandbox(sbDocker, "/repo", "agy", []string{"-p", "hi"})
	joined := strings.Join(args, " ")
	if bin != "docker" {
		t.Fatalf("expected docker, got %q", bin)
	}
	for _, want := range []string{
		"--init",
		"--cap-drop ALL",
		"--security-opt no-new-privileges",
		"--read-only",
		"--tmpfs /tmp",
		"--pids-limit",
		"--network none",
		"-e MY_CUSTOM_VAR",
		extraDir + ":" + extraDir + ":ro",
		"my-img agy -p hi",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("docker args missing %q: %s", want, joined)
		}
	}
	if runtime.GOOS != "windows" && !strings.Contains(joined, "--user ") {
		t.Fatalf("docker args missing --user on unix: %s", joined)
	}

	sbBwrap := store.SandboxCfg{
		Mode:    "bwrap",
		Network: "none",
		Env:     []string{"MY_CUSTOM_VAR"},
		Mounts:  []string{extraDir + ":ro"},
	}
	bin2, args2 := WrapSandbox(sbBwrap, "/repo", "agy", []string{"-p", "hi"})
	joined2 := strings.Join(args2, " ")
	if bin2 != "bwrap" {
		t.Fatalf("expected bwrap, got %q", bin2)
	}
	for _, want := range []string{
		"--ro-bind-try /lib64 /lib64",
		"--ro-bind-try /sbin /sbin",
		"--proc /proc",
		"--dev /dev",
		"--tmpfs /tmp",
		"--new-session",
		"--unshare-ipc",
		"--unshare-uts",
		"--clearenv",
		"--setenv MY_CUSTOM_VAR val123",
		"--ro-bind " + extraDir + " " + extraDir,
		"--unshare-net",
		"agy -p hi",
	} {
		if !strings.Contains(joined2, want) {
			t.Fatalf("bwrap args missing %q: %s", want, joined2)
		}
	}
}

func TestValidateSandboxMounts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HLOOP_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	// Relative path refused.
	if _, err := ValidateSandboxMounts([]string{"relative/path:ro"}); err == nil {
		t.Fatal("expected relative path to be refused")
	}
	// Missing path refused.
	if _, err := ValidateSandboxMounts([]string{filepath.Join(t.TempDir(), "does-not-exist") + ":ro"}); err == nil {
		t.Fatal("expected missing path to be refused")
	}
	// ConfigHome itself refused.
	if _, err := ValidateSandboxMounts([]string{store.ConfigHome() + ":ro"}); err == nil {
		t.Fatal("expected ConfigHome to be refused")
	}
	// Subdir inside ConfigHome refused.
	sub := filepath.Join(store.ConfigHome(), "sub")
	_ = os.MkdirAll(sub, 0o750)
	if _, err := ValidateSandboxMounts([]string{sub + ":ro"}); err == nil {
		t.Fatal("expected subdir of ConfigHome to be refused")
	}
	// Valid external directory accepted.
	okDir := t.TempDir()
	if _, err := ValidateSandboxMounts([]string{okDir + ":ro"}); err != nil {
		t.Fatalf("expected valid dir to pass, got: %v", err)
	}
}

func TestFakeDockerAndBwrapRecordArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fake binary test")
	}
	fakeBinDir := t.TempDir()
	logFile := filepath.Join(t.TempDir(), "args.txt")
	script := "#!/bin/sh\necho \"$@\" > \"" + logFile + "\"\n"
	for _, name := range []string{"docker", "bwrap"} {
		p := filepath.Join(fakeBinDir, name)
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", fakeBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, mode := range []string{"docker", "bwrap"} {
		bin, args := WrapSandbox(store.SandboxCfg{Mode: mode, Image: "img"}, t.TempDir(), "echo", []string{"ok"})
		if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
			t.Fatalf("fake %s failed: %v\n%s", mode, err, string(out))
		}
		got, err := os.ReadFile(logFile)
		if err != nil || !strings.Contains(string(got), "echo ok") {
			t.Fatalf("fake %s did not record expected args: %v (%s)", mode, err, string(got))
		}
	}
}

func TestRealBwrapExecution(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bwrap is Linux-only")
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap not installed")
	}
	ws := t.TempDir()
	bin, args := WrapSandbox(store.SandboxCfg{Mode: "bwrap"}, ws, "sh", []string{"-c", "echo sandbox-ok"})
	out, err := exec.Command(bin, args...).CombinedOutput()
	if err != nil {
		t.Skipf("bwrap user namespaces unavailable in this environment: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	if !strings.Contains(string(out), "sandbox-ok") {
		t.Fatalf("unexpected bwrap output: %s", string(out))
	}
}
