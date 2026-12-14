package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hloop/internal/store"
)

func runHloopSetupTest(t *testing.T, dir, home string, args ...string) string {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"HLOOP_HOME="+home, "XDG_CONFIG_HOME="+home,
		"HLOOP_AGENT=", "HLOOP_PROJECT=", "HLOOP_ROLE=",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("hloop %v failed: %v\n%s", args, err, string(out))
	}
	return string(out)
}

func TestSetupGlobalAndInitInheritance(t *testing.T) {
	home := newHome(t)

	// Configure global defaults via hloop setup.
	out := runHloopSetupTest(t, home, home, "setup", "--adapter", "agy", "--tier", "standard", "--agents", "reviewer")
	if !strings.Contains(out, "adapter: agy") || !strings.Contains(out, "tier: standard") {
		t.Fatalf("unexpected setup output: %s", out)
	}

	// Verify hloop setup --show displays saved defaults.
	showOut := runHloopSetupTest(t, home, home, "setup", "--show")
	if !strings.Contains(showOut, "adapter: agy") || !strings.Contains(showOut, "tier:    standard") || !strings.Contains(showOut, "reviewer") {
		t.Fatalf("unexpected setup --show output:\n%s", showOut)
	}

	// Create a new project via hloop init --yes and verify it inherits defaults.
	projDir := filepath.Join(t.TempDir(), "demo")
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t, projDir, "init", "-q")
	runHloopSetupTest(t, projDir, home, "init", "--yes")

	p := store.Project{Root: projDir}
	cfg, err := p.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Agents["builder"].Adapter != "agy" {
		t.Fatalf("expected builder adapter agy, got %q", cfg.Agents["builder"].Adapter)
	}
	if cfg.Agents["builder"].Tier != "standard" {
		t.Fatalf("expected builder tier standard, got %q", cfg.Agents["builder"].Tier)
	}
	if _, ok := cfg.Agents["reviewer"]; !ok {
		t.Fatalf("expected reviewer agent to be inherited from global defaults")
	}

	// Update project-only settings via hloop setup --project.
	runHloopSetupTest(t, projDir, home, "setup", "--project", "--adapter", "claude-code", "--tier", "critical")
	cfg2, err := p.LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig after project setup: %v", err)
	}
	if cfg2.Agents["builder"].Adapter != "claude-code" || cfg2.Agents["builder"].Tier != "critical" {
		t.Fatalf("unexpected project config after setup --project: %+v", cfg2.Agents["builder"])
	}
}
