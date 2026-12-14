package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// AuditEvent is a single structured security/compliance audit log entry.
type AuditEvent struct {
	Time    time.Time `json:"time"`
	Actor   string    `json:"actor"`             // e.g. "telegram:12345", "cli", "engine"
	Action  string    `json:"action"`            // e.g. "remote.approve", "remote.run", "trust.approve"
	Project string    `json:"project,omitempty"` // project name
	Target  string    `json:"target,omitempty"`  // e.g. task/blocker/decision ID
	Outcome string    `json:"outcome"`           // "ok", "denied", "error"
	Detail  string    `json:"detail,omitempty"`
}

// AppendAudit appends one JSONL audit entry to .loop/audit.jsonl (if p.Root != "")
// or <ConfigHome>/audit.jsonl with 0600 permissions.
func AppendAudit(p Project, ev AuditEvent) error {
	if ev.Time.IsZero() {
		ev.Time = time.Now().UTC()
	}
	path := filepath.Join(ConfigHome(), "audit.jsonl")
	if p.Root != "" {
		path = p.Path("audit.jsonl")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}
