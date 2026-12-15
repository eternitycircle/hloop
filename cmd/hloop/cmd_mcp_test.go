package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hloop/internal/store"
)

func TestBudgetParseAndExceeded(t *testing.T) {
	v, ok := store.ParseCostUSD("Turn complete. Cost: $0.42\n")
	if !ok || v != 0.42 {
		t.Fatalf("expected 0.42, got %v (%v)", v, ok)
	}
	if !store.BudgetExceeded(1.50, 1.00) {
		t.Fatal("expected budget exceeded")
	}
	if store.BudgetExceeded(0.50, 1.00) || store.BudgetExceeded(5.00, 0) {
		t.Fatal("unexpected budget exceeded")
	}
}

func TestMCPServeInitializeAndStatus(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(dir, ".loop"), 0o750); err != nil {
		t.Fatal(err)
	}
	p := store.Project{Root: dir}
	if err := p.SaveConfig(store.DefaultConfig("proj", "agy")); err != nil {
		t.Fatal(err)
	}

	in := strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n" +
			`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n" +
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"hloop_status"}}` + "\n",
	)
	var out bytes.Buffer
	if err := serveMCP(p, "proj", in, &out); err != nil {
		t.Fatalf("serveMCP: %v", err)
	}
	s := out.String()
	if !strings.Contains(s, `"protocolVersion"`) || !strings.Contains(s, `"hloop_status"`) || !strings.Contains(s, `proj:`) {
		t.Fatalf("unexpected MCP output:\n%s", s)
	}
}
