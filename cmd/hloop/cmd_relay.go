package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"hloop/internal/notify"
	"hloop/internal/store"
)

func cmdRelay(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop relay serve [--listen 127.0.0.1:8787] [--token env:HLOOP_RELAY_TOKEN] [--users-file users.json] [--tls-cert cert.pem --tls-key key.pem] [--trusted-proxy cidr,...] | connect [--url ...] [--token ...] [--user slack:U...] [--allow-insecure-http] | status")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "serve":
		fs := newFS("relay serve")
		listen := fs.String("listen", "127.0.0.1:8787", "address to listen on (default loopback 127.0.0.1:8787)")
		token := fs.String("token", "env:HLOOP_RELAY_TOKEN", "shared bearer token for /v1/inbound (or env:VAR_NAME)")
		usersFile := fs.String("users-file", "", "optional 0600 JSON file mapping immutable user_id -> per-user Bearer token")
		tlsCert := fs.String("tls-cert", "", "path to TLS certificate PEM file")
		tlsKey := fs.String("tls-key", "", "path to TLS private key PEM file")
		trustedProxy := fs.String("trusted-proxy", "", "comma-separated proxy CIDRs/IPs whose X-Forwarded-For header is trusted")
		if _, err := parseArgs(fs, rest); err != nil {
			return err
		}
		if (*tlsCert == "") != (*tlsKey == "") {
			return fmt.Errorf("--tls-cert and --tls-key must both be provided")
		}
		tok := store.ResolveSecret(*token)
		if tok == "" {
			return fmt.Errorf("relay token is empty: pass --token or set HLOOP_RELAY_TOKEN")
		}
		srv := notify.NewRelayServer(tok)
		if strings.TrimSpace(*trustedProxy) != "" {
			proxies, err := notify.ParseTrustedProxies(*trustedProxy)
			if err != nil {
				return err
			}
			srv.TrustedProxies = proxies
		}
		if strings.TrimSpace(*usersFile) != "" {
			b, err := os.ReadFile(strings.TrimSpace(*usersFile))
			if err != nil {
				return fmt.Errorf("read --users-file: %w", err)
			}
			var ut map[string]string
			if err := json.Unmarshal(b, &ut); err != nil {
				return fmt.Errorf("parse --users-file: %w", err)
			}
			srv.UserTokens = ut
			fmt.Printf("Loaded %d per-user relay tokens from %s\n", len(ut), *usersFile)
		}
		httpSrv := &http.Server{
			Addr:              *listen,
			Handler:           srv.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
		}
		if *tlsCert != "" {
			fmt.Printf("hloop relay listening on https://%s (TLS enabled)\n", *listen)
			fmt.Println("Endpoints: GET /healthz, POST /v1/inbound, GET /v1/poll?user=<id>, POST /v1/reply")
			return httpSrv.ListenAndServeTLS(*tlsCert, *tlsKey)
		}
		if !notify.IsLoopbackAddr(*listen) {
			fmt.Fprintf(os.Stderr, "WARNING: hloop relay is listening on non-loopback address %s WITHOUT TLS.\n", *listen)
			fmt.Fprintf(os.Stderr, "         Bearer tokens will be sent unencrypted unless a TLS-terminating proxy is in front.\n")
		}
		fmt.Printf("hloop relay listening on http://%s\n", *listen)
		fmt.Println("Endpoints: GET /healthz, POST /v1/inbound, GET /v1/poll?user=<id>, POST /v1/reply")
		return httpSrv.ListenAndServe()

	case "connect":
		fs := newFS("relay connect")
		rawURL := fs.String("url", "", "relay server URL (e.g. https://relay.example.com)")
		token := fs.String("token", "", "relay bearer token (or env:VAR_NAME)")
		userID := fs.String("user", "", "your immutable user ID (e.g. slack:U012AB3CD)")
		allowInsecureHTTP := fs.Bool("allow-insecure-http", false, "allow plain http:// for non-loopback relay URLs")
		save := fs.Bool("save", true, "save relay settings to notify.json")
		if _, err := parseArgs(fs, rest); err != nil {
			return err
		}
		g, _ := store.LoadGlobal()
		u := strings.TrimSpace(*rawURL)
		if u == "" {
			u = g.Relay.URL
		}
		tokRaw := strings.TrimSpace(*token)
		if tokRaw == "" {
			tokRaw = g.Relay.Token
		}
		uid := strings.TrimSpace(*userID)
		if uid == "" {
			uid = g.Relay.UserID
		}
		if u == "" || store.ResolveSecret(tokRaw) == "" || uid == "" {
			return fmt.Errorf("usage: hloop relay connect --url <https://...> --token <token-or-env:VAR> --user <slack:U...>")
		}
		if err := notify.ValidateRelayConnectURL(u, *allowInsecureHTTP); err != nil {
			return err
		}
		if *save {
			g.Relay = store.RelayCfg{URL: u, Token: tokRaw, UserID: uid}
			if err := store.SaveGlobal(g); err != nil {
				return err
			}
		}
		bot := notify.NewBot(g, exePath(), os.Stdout)
		client := &notify.RelayClient{
			BaseURL: u,
			Token:   store.ResolveSecret(tokRaw),
			UserID:  uid,
			Handler: func(ctx context.Context, req notify.RelayRequest) string {
				return bot.Exec(ctx, req.Text, nil).Text
			},
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		fmt.Printf("Connected to relay %s as %s (Ctrl+C to stop)...\n", u, uid)
		for ctx.Err() == nil {
			if _, err := client.PollOnce(ctx); err != nil && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "relay: %v (retrying in 3s)\n", err)
				select {
				case <-ctx.Done():
				case <-time.After(3 * time.Second):
				}
			}
		}
		return nil

	case "status":
		g, _ := store.LoadGlobal()
		if g.Relay.URL == "" {
			fmt.Println("relay: not configured (run `hloop relay connect --url ... --token ... --user ...`)")
			return nil
		}
		fmt.Printf("relay: %s (user: %s)\n", g.Relay.URL, g.Relay.UserID)
		return nil
	}
	return fmt.Errorf("unknown relay command %q (serve, connect, or status)", sub)
}
