package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"hloop/internal/store"
)

type mcpReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResp struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

func serveMCP(p store.Project, name string, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	enc := json.NewEncoder(out)
	emptySchema := map[string]any{"type": "object", "properties": map[string]any{}}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req mcpReq
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(mcpResp{JSONRPC: "2.0", Error: map[string]any{"code": -32700, "message": "parse error"}})
			continue
		}
		switch req.Method {
		case "initialize":
			_ = enc.Encode(mcpResp{
				JSONRPC: "2.0", ID: req.ID,
				Result: map[string]any{
					"protocolVersion": "2024-11-05",
					"serverInfo":      map[string]string{"name": "hloop", "version": version},
					"capabilities":    map[string]any{"tools": map[string]any{}},
				},
			})
		case "tools/list":
			_ = enc.Encode(mcpResp{
				JSONRPC: "2.0", ID: req.ID,
				Result: map[string]any{
					"tools": []map[string]any{
						{"name": "hloop_status", "description": "Get current hloop project status", "inputSchema": emptySchema},
						{"name": "hloop_tasks", "description": "List tasks in the hloop ledger", "inputSchema": emptySchema},
					},
				},
			})
		case "tools/call":
			var params struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(req.Params, &params)
			var text string
			switch params.Name {
			case "hloop_status":
				text = store.StatusText(p, name, time.Now())
			case "hloop_tasks":
				l, err := store.LoadLedger(p)
				if err != nil {
					_ = enc.Encode(mcpResp{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32000, "message": err.Error()}})
					continue
				}
				b, _ := json.MarshalIndent(l.Tasks, "", "  ")
				text = string(b)
			default:
				_ = enc.Encode(mcpResp{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32601, "message": "unknown tool"}})
				continue
			}
			_ = enc.Encode(mcpResp{
				JSONRPC: "2.0", ID: req.ID,
				Result: map[string]any{
					"content": []map[string]string{{"type": "text", "text": text}},
				},
			})
		default:
			if req.ID != nil {
				_ = enc.Encode(mcpResp{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32601, "message": "method not found"}})
			}
		}
	}
	return sc.Err()
}

func cmdMCP(args []string) error {
	if err := humanOnly("start the MCP server"); err != nil {
		return err
	}
	if len(args) == 0 || args[0] != "serve" {
		return fmt.Errorf("usage: hloop mcp serve [-C <dir|name>]")
	}
	fs := newFS("mcp serve")
	dir := fs.String("C", "", "project directory or name")
	if _, err := parseArgs(fs, args[1:]); err != nil {
		return err
	}
	p, cfg, err := loadProject(*dir)
	if err != nil {
		return err
	}
	return serveMCP(p, projectName(p, cfg), os.Stdin, os.Stdout)
}
