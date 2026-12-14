package engine

import (
	"testing"

	"hloop/internal/store"
)

func TestCheckPathScope(t *testing.T) {
	g := store.Guards{
		AllowedPaths: []string{"internal/", "cmd/"},
		DeniedPaths:  []string{"internal/store/trust.go", ".github/"},
	}
	bad := CheckPathScope(g, []string{
		"internal/engine/guard.go",
		"internal/store/trust.go",
		"README.md",
		".github/workflows/ci.yml",
	})
	if len(bad) != 3 {
		t.Fatalf("expected 3 violations, got %v", bad)
	}
}
