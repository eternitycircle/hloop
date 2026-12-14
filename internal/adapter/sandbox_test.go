package adapter

import (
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

func TestWrapSandboxDockerAndBwrap(t *testing.T) {
	bin, args := WrapSandbox(store.SandboxCfg{Mode: "docker", Image: "my-img", Network: "none"}, "/repo", "agy", []string{"-p", "hi"})
	if bin != "docker" || !strings.Contains(strings.Join(args, " "), "--network none my-img agy -p hi") {
		t.Fatalf("unexpected docker wrap: %s %v", bin, args)
	}

	bin2, args2 := WrapSandbox(store.SandboxCfg{Mode: "bwrap", Network: "none"}, "/repo", "agy", []string{"-p", "hi"})
	if bin2 != "bwrap" || !strings.Contains(strings.Join(args2, " "), "--unshare-net agy -p hi") {
		t.Fatalf("unexpected bwrap wrap: %s %v", bin2, args2)
	}
}
