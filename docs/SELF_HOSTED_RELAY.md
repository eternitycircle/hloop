# Self-Hosted Multi-User Relay (`hloop relay`)

When multiple developers in a Slack workspace, Discord server, or Microsoft Teams org want to message **one** shared `@hloop` bot without creating separate bots per person, run **`hloop relay`** on a small VM, container, or shared box.

It scales from **2–3 developers on a single $5 VPS** up to an **enterprise Kubernetes deployment**—with zero third-party dependencies.

---

## How It Works
1. **One shared bot** in Slack / Discord / Teams forwards inbound messages to `POST /v1/inbound` on your `hloop relay` server with the sender's **immutable platform User ID** (e.g. `slack:U012AB3CD`, `discord:123456789012345678`, `teams:<entra-oid>`).
2. **Each developer's laptop** connects *outbound* via HTTPS long-polling (`hloop relay connect`)—no inbound firewall ports or VPN changes needed.
3. **Strict identity isolation**: `hloop relay` routes messages **exclusively** to the connected laptop matching that immutable `user_id`. Alice's messages never reach Bob's `hloop`.

---

## Quick Start (2–3 Developers)

### 1. Start the relay server (on a shared box or VPS)
```bash
export HLOOP_RELAY_TOKEN="$(openssl rand -hex 32)"
hloop relay serve --listen 127.0.0.1:8787 --token env:HLOOP_RELAY_TOKEN
```
Put a standard TLS reverse proxy (Caddy, nginx, or Cloudflare Tunnel) in front of `127.0.0.1:8787` so all traffic uses HTTPS.

Health check endpoint: `GET /healthz` → `200 ok`.

### 2. Connect each developer's laptop
```bash
export HLOOP_RELAY_TOKEN="<shared-token>"
hloop relay connect \
  --url https://relay.yourteam.example \
  --token env:HLOOP_RELAY_TOKEN \
  --user slack:U012AB3CD
```
Settings are saved to `~/.config/harness-loop/notify.json` (`0600`), so future runs only need `hloop relay connect`.

Check status anytime:
```bash
hloop relay status
```

---

## Enterprise Deployment Notes
* **TLS & Network**: Terminate TLS at your corporate ingress/reverse proxy; bind `hloop relay serve` to `127.0.0.1:8787` or a private pod interface.
* **Per-User Token Isolation**: Pass `--users-file users.json` (a `0600` JSON file mapping immutable `user_id` to per-user Bearer token) to `hloop relay serve`:
  ```bash
  hloop relay serve --listen 127.0.0.1:8787 --token env:HLOOP_RELAY_TOKEN --users-file /etc/hloop/users.json
  ```
  Each developer's token can only poll and reply for their own immutable `user_id` and can never impersonate a teammate. Clients also verify `req.UserID == c.UserID` locally.
* **Immutable Identity**: Always key `--user` on the platform's immutable ID (`slack:U...`, `discord:<snowflake>`, `teams:<entra-oid>`), never display names or usernames.
* **RBAC (for shared build boxes)**: If multiple engineers share a single `hloop` instance instead of separate laptops, use:
  ```bash
  hloop notify role set slack U012AB3CD admin
  hloop notify role set slack U098ZY7XW approver
  hloop notify role set slack U055VIEW1 viewer
  hloop notify role list
  ```
* **2FA & Audit**: Combine with `hloop notify totp setup` (`/unlock <code>`) and `.loop/audit.jsonl` for full compliance logging.
