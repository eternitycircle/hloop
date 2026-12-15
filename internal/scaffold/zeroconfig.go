package scaffold

import (
	"os"
	"path/filepath"

	"hloop/internal/store"
)

// DetectTestGate inspects root for common project manifests and returns a
// sensible default test gate command.
func DetectTestGate(root string) (store.Gate, bool) {
	checks := []struct {
		file string
		run  []string
	}{
		{"go.mod", []string{"go", "test", "./..."}},
		{"package.json", []string{"npm", "test"}},
		{"pyproject.toml", []string{"pytest"}},
		{"pytest.ini", []string{"pytest"}},
		{"Cargo.toml", []string{"cargo", "test"}},
	}
	for _, c := range checks {
		if _, err := os.Stat(filepath.Join(root, c.file)); err == nil {
			return store.Gate{Name: "test", Run: c.run}, true
		}
	}
	return store.Gate{}, false
}
