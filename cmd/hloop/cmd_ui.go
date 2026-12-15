package main

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"hloop/internal/notify"
	"hloop/internal/store"
)

func uiHandler(p store.Project, name string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		l, _ := store.LoadLedger(p)
		s := p.LoadState()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"project": name,
			"status":  store.EffectiveStatus(p, s, l, time.Now()),
			"tasks":   l.Tasks,
			"ideas":   l.OpenIdeas(),
		})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		l, _ := store.LoadLedger(p)
		s := p.LoadState()
		eff := store.EffectiveStatus(p, s, l, time.Now())
		var pending, inProg, done strings.Builder
		for _, t := range l.Tasks {
			card := fmt.Sprintf("<div class='card'><b>%s</b> %s</div>", html.EscapeString(t.ID), html.EscapeString(t.Title))
			switch t.Status {
			case store.TaskInProgress:
				inProg.WriteString(card)
			case store.TaskDone:
				done.WriteString(card)
			default:
				pending.WriteString(card)
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'")
		fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="refresh" content="5"><title>hloop — %s</title>
<style>body{font-family:system-ui,sans-serif;background:#0f172a;color:#e2e8f0;margin:24px}h1{margin:0 0 8px}.cols{display:grid;grid-template-columns:repeat(3,1fr);gap:16px;margin-top:16px}.col{background:#1e293b;border-radius:10px;padding:12px}.card{background:#334155;border-radius:6px;padding:8px 10px;margin:8px 0;font-size:14px}.badge{display:inline-block;padding:2px 8px;border-radius:999px;background:#38bdf8;color:#0f172a;font-weight:600;font-size:12px}</style>
</head><body><h1>hloop: %s <span class="badge">%s</span></h1>
<div class="cols"><div class="col"><h3>Pending</h3>%s</div><div class="col"><h3>In Progress</h3>%s</div><div class="col"><h3>Done</h3>%s</div></div></body></html>`,
			html.EscapeString(name), html.EscapeString(name), html.EscapeString(strings.ToUpper(eff)),
			pending.String(), inProg.String(), done.String(),
		)
	})
	// Guard against DNS rebinding and set standard security headers.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Host != "" && !notify.IsLoopbackAddr(r.Host) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func cmdUI(args []string) error {
	if err := humanOnly("start the local UI"); err != nil {
		return err
	}
	fs := newFS("ui")
	dir := fs.String("C", "", "project directory or name")
	listen := fs.String("listen", "127.0.0.1:8788", "loopback address to serve the local UI")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	if !notify.IsLoopbackAddr(*listen) {
		return fmt.Errorf("hloop ui only binds to loopback addresses (e.g. 127.0.0.1:8788), refusing %q", *listen)
	}
	p, cfg, err := loadProject(*dir)
	if err != nil {
		return err
	}
	name := projectName(p, cfg)
	srv := &http.Server{
		Addr:              *listen,
		Handler:           uiHandler(p, name),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Printf("hloop UI for %q listening at http://%s (Ctrl+C to stop)\n", name, *listen)
	return srv.ListenAndServe()
}
