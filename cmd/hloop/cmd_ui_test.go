package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hloop/internal/store"
)

func TestUIHandlerRendersKanbanAndEscapesHTML(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(dir, ".loop"), 0o750); err != nil {
		t.Fatal(err)
	}
	p := store.Project{Root: dir}
	if err := p.SaveConfig(store.DefaultConfig("proj", "agy")); err != nil {
		t.Fatal(err)
	}
	_ = store.UpdateLedger(p, func(l *store.Ledger) error {
		l.AddTask("<script>alert(1)</script>", "", "cli", store.TaskPending, false)
		return nil
	})

	h := uiHandler(p, "proj")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Fatalf("XSS vulnerability: unescaped script tag in UI HTML")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("expected escaped task title in UI HTML")
	}

	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rr2.Code != http.StatusOK || !strings.Contains(rr2.Body.String(), `"project":"proj"`) {
		t.Fatalf("unexpected /api/status response: %d %s", rr2.Code, rr2.Body.String())
	}
}
