package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupTrustTestProj(t *testing.T) Project {
	t.Helper()
	dir := t.TempDir()
	p := Project{Root: dir}
	if err := os.MkdirAll(p.Path("prompts"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := p.SaveConfig(DefaultConfig("test", "agy")); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTrustFingerprintV2NoCollision(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HLOOP_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	p1 := setupTrustTestProj(t)
	if err := os.WriteFile(p1.Path("prompts", "a.md"), []byte("X"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p1.Path("prompts", "b.md"), []byte("Y"), 0o600); err != nil {
		t.Fatal(err)
	}

	p2 := setupTrustTestProj(t)
	if err := os.WriteFile(p2.Path("prompts", "a.md"), []byte("X\x00prompts/b.md\x00Y"), 0o600); err != nil {
		t.Fatal(err)
	}

	fp1, err := p1.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	fp2, err := p2.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(fp1, "v2:") || !strings.HasPrefix(fp2, "v2:") {
		t.Fatalf("expected v2: prefix, got %q and %q", fp1, fp2)
	}
	if fp1 == fp2 {
		t.Fatalf("colliding file sets produced identical v2 fingerprint: %s", fp1)
	}
}

func TestTrustLegacyMigrationAndTampering(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HLOOP_HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	p := setupTrustTestProj(t)
	if err := os.WriteFile(p.Path("prompts", "a.md"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Untrusted with no record.
	if p.IsTrusted() || p.HasTrustRecord() {
		t.Fatal("new project should be untrusted and have no trust record")
	}

	// Simulate a legacy (pre-v2) 64-hex trust.json entry.
	leg, err := p.legacyFingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if len(leg) != 64 || strings.HasPrefix(leg, "v2:") {
		t.Fatalf("expected 64-char bare hex legacy fingerprint, got %q", leg)
	}
	if err := writeJSON(trustPath(), map[string]string{trustKey(p.Root): leg}, 0o600); err != nil {
		t.Fatal(err)
	}

	// First IsTrusted() should match legacy and upgrade stored entry to v2:.
	if !p.IsTrusted() {
		t.Fatal("project with valid legacy trust entry should be trusted")
	}
	if !p.HasTrustRecord() {
		t.Fatal("expected HasTrustRecord to be true")
	}
	stored := loadTrust()[trustKey(p.Root)]
	if !strings.HasPrefix(stored, "v2:") {
		t.Fatalf("expected legacy trust entry to be upgraded to v2:, got %q", stored)
	}

	// Modifying a file untrusts it.
	if err := os.WriteFile(p.Path("prompts", "a.md"), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.IsTrusted() {
		t.Fatal("modifying a prompt should untrust the project")
	}
	if err := p.Trust(); err != nil {
		t.Fatal(err)
	}

	// Adding a file untrusts it.
	if err := os.WriteFile(p.Path("prompts", "extra.md"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.IsTrusted() {
		t.Fatal("adding a prompt should untrust the project")
	}
	if err := p.Trust(); err != nil {
		t.Fatal(err)
	}

	// Renaming a file untrusts it.
	if err := os.Rename(p.Path("prompts", "extra.md"), p.Path("prompts", "renamed.md")); err != nil {
		t.Fatal(err)
	}
	if p.IsTrusted() {
		t.Fatal("renaming a prompt should untrust the project")
	}
	if err := p.Trust(); err != nil {
		t.Fatal(err)
	}

	// Removing a file untrusts it.
	if err := os.Remove(filepath.Join(p.Path("prompts"), "renamed.md")); err != nil {
		t.Fatal(err)
	}
	if p.IsTrusted() {
		t.Fatal("removing a prompt should untrust the project")
	}
}
