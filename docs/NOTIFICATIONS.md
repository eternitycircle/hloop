# Notifications & Remote Control

`hloop` can push project events (blockers, completions, rate limits, errors, reviews, digests, and guardrail alerts) to multiple channels, and supports two-way remote control via **Slack**, **Discord**, **Microsoft Teams**, and **Telegram**.

## Supported Channels

| Channel | Modes | Setup Command | Remove Command |
| :--- | :--- | :--- | :--- |
| **Slack** | Webhook or Bot (1-click App Manifest / Socket Mode) | `hloop notify setup slack [--bot]` | `hloop notify off slack` |
| **Discord** | Webhook or Bot (Gateway) | `hloop notify setup discord [--bot]` | `hloop notify off discord` |
| **Microsoft Teams** | Webhook or Entra ID SSO (Device Code) | `hloop notify setup teams [--sso]` | `hloop notify off teams` |
| **Generic Webhook** | JSON POST + optional HMAC-SHA256 | `hloop notify setup webhook` | `hloop notify off webhook` |
| **Telegram** | Two-way chat & inline buttons | `hloop notify setup telegram` | `hloop notify off telegram` |
| **ntfy** | One-way push alerts | `hloop notify setup ntfy` | `hloop notify off ntfy` |
| **Desktop** | Local OS notification | Enabled by default | `hloop notify off desktop` |

Use `hloop notify mode slack|discord|teams 1-way|2-way` to switch between 1-way alerts and 2-way chat control. Use `hloop notify status` to see active channels, `hloop notify test` to send a test alert, `hloop notify listen` to run all configured 2-way listeners, `hloop notify off all` to turn off all channels, `hloop notify totp setup|disable|status` for 2FA, `hloop notify policy allow|disable|clear|show` for corporate channel restrictions, and `hloop notify role set|list|remove` for team RBAC.

## Single-User Lock & Immutable-ID RBAC
Slack, Discord, and Teams bots lock to your **immutable platform User ID** (`U...`, Snowflake, or Entra `oid`) by default—never display names or usernames. Other workspace members are denied unless you explicitly grant a role (`viewer`, `approver`, or `admin`):

```bash
hloop notify role set slack U012AB3CD approver
hloop notify role list
hloop notify role remove slack U012AB3CD
```

For sharing **one** workspace bot across multiple developers' separate laptops, see [Self-Hosted Multi-User Relay](SELF_HOSTED_RELAY.md).

### Generic Webhook Signing
When `webhook.secret` is set, `hloop` signs the raw JSON request body with HMAC-SHA256 and sends the hex digest in the `X-Hloop-Signature-256: sha256=<hex>` header.

## Avoiding Plaintext Secrets (`env:VAR`)
Any secret field in `~/.config/harness-loop/notify.json` (`telegram.token`, `slack.webhook_url`, `discord.webhook_url`, `teams.webhook_url`, `webhook.url`, `webhook.secret`, `totp.secret`) supports `env:VAR_NAME` indirection:

```json
{
  "slack": { "webhook_url": "env:HLOOP_SLACK_WEBHOOK" },
  "webhook": { "url": "https://hooks.example.com/hloop", "secret": "env:HLOOP_WEBHOOK_SECRET" }
}
```

`hloop` automatically strips `HLOOP_*` notification and 2FA secret environment variables before launching AI agent subprocesses.

## Corporate Channel Policy
Organizations can restrict which notification channels are permitted:
* **Environment lockdown (highest priority)**: set `HLOOP_ALLOWED_CHANNELS=slack,teams` (comma-separated). Any channel not in this list is blocked regardless of local config.
* **Config policy (CLI or `notify.json`)**:
  ```bash
  hloop notify policy allow slack,teams
  hloop notify policy disable telegram,ntfy
  hloop notify policy show
  hloop notify policy clear
  ```

## Two-Way Remote Control & TOTP 2FA
Run `hloop notify setup telegram` (or `slack --bot`, `discord --bot`, `teams --sso`) to connect two-way chat, and `hloop notify service install` to keep the listener running.

Send `/help` in chat for the full grouped command list, or `/projects` to switch projects (with inline buttons on Telegram).

### Optional 2FA Step-Up Authentication (RFC 6238 TOTP)
Enable TOTP 2FA with:

```bash
hloop notify totp setup --window 15     # renders a terminal QR code + manual key and verifies a 6-digit code
hloop notify totp status
hloop notify totp disable
```

When `totp.enabled` is `true` in `notify.json`:
* Read-only commands (`/status`, `/tasks`, `/show`, `/blockers`, `/decisions`, `/ideas`, `/lessons`, `/projects`, `/use`, `/help`) remain immediately accessible.
* High-impact commands and buttons (`/run`, `/pause`, `/resume`, `/review`, `/approve`, `/discard`, `/decide`, `/add`, `/answer`, `/note`) require `/unlock <6-digit-code>` first (default 15-minute unlock window).
* **Replay & brute-force protection**: each TOTP code is single-use (replayed codes within the same 30-second step are rejected and audited as `denied`), and 5 consecutive failed `/unlock` attempts lock `/unlock` for 15 minutes.
* **Channel visibility**: Slack and Discord bot replies are posted into the configured channel and are visible to every member of that channel.
* **Live reload**: `hloop notify listen` live-reloads `notify.json`, so TOTP, policy, and role updates apply without restarting the listener.
* All remote commands and unlock attempts are recorded in `.loop/audit.jsonl`.
