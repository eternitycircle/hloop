package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hloop/internal/scaffold"
	"hloop/internal/store"
)

func TestDetectTestGate(t *testing.T) {
	dir := t.TempDir()
	if _, ok := scaffold.DetectTestGate(dir); ok {
		t.Fatal("expected no gate in empty dir")
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g, ok := scaffold.DetectTestGate(dir)
	if !ok || g.Name != "test" || strings.Join(g.Run, " ") != "go test ./..." {
		t.Fatalf("unexpected detected gate: ok=%v gate=%+v", ok, g)
	}
}

func TestDoctorFixAddsDetectedGate(t *testing.T) {
	home := newHome(t)
	t.Setenv("HLOOP_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module demo\ngo 1.24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runHloopSetupTest(t, dir, home, "init", "--yes")

	p := store.Project{Root: dir}
	cfgBefore, _ := p.LoadConfig()
	cfgBefore.Gates = nil
	if err := p.SaveConfig(cfgBefore); err != nil {
		t.Fatal(err)
	}
	if err := p.Trust(); err != nil {
		t.Fatal(err)
	}

	// Run doctor --fix directly: on CI runners without a real harness (claude/agy)
	// installed on PATH, doctor exits 1 for the missing harness even after fixing the gate.
	cmd := exec.Command(binPath, "doctor", "--fix")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"HLOOP_HOME="+home, "XDG_CONFIG_HOME="+home,
		"HLOOP_AGENT=", "HLOOP_PROJECT=", "HLOOP_ROLE=",
	)
	outBytes, _ := cmd.CombinedOutput()
	out := string(outBytes)
	if !strings.Contains(out, "fixed: added detected test gate") {
		t.Fatalf("expected doctor --fix to add test gate, got:\n%s", out)
	}
	cfgAfter, _ := p.LoadConfig()
	if len(cfgAfter.Gates) != 1 || cfgAfter.Gates[0].Name != "test" {
		t.Fatalf("expected test gate after doctor --fix, got %+v", cfgAfter.Gates)
	}
}
