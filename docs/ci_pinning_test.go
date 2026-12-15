package docs

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var shaPinnedUses = regexp.MustCompile(`@[0-9a-f]{40}(\s|$|#)`)

func TestWorkflowActionsPinnedToFullSHA(t *testing.T) {
	wfDir := filepath.Join("..", ".github", "workflows")
	entries, err := os.ReadDir(wfDir)
	if err != nil {
		t.Fatalf("read workflows dir: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".yml") && !strings.HasSuffix(e.Name(), ".yaml")) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(wfDir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.HasPrefix(trimmed, "uses:") || strings.HasPrefix(trimmed, "- uses:") {
				if !shaPinnedUses.MatchString(trimmed) {
					t.Errorf("%s:%d: unpinned action (must use 40-char commit SHA): %s", e.Name(), i+1, trimmed)
				}
			}
		}
	}
}
