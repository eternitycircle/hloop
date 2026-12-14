# Notifications & Remote Control

`hloop` can push project events (blockers, completions, rate limits, errors, reviews, digests, and guardrail alerts) to multiple channels, and supports two-way remote control via Telegram.

## Supported Channels

| Channel | Direction | Setup / Config |
| :--- | :--- | :--- |
| **Slack** | One-way alerts (Incoming Webhook) | `slack.webhook_url` in `notify.json` |
| **Discord** | One-way alerts (Webhook) | `discord.webhook_url` in `notify.json` |
| **Microsoft Teams** | One-way alerts (`MessageCard` Webhook) | `teams.webhook_url` in `notify.json` |
| **Generic Webhook** | One-way JSON POST + optional HMAC-SHA256 signature | `webhook.url` and `webhook.secret` in `notify.json` |
| **Telegram** | Two-way chat & inline buttons (one paired user) | `hloop notify setup telegram` |
| **ntfy** | One-way push alerts | `hloop notify setup ntfy` |
| **Desktop** | Local OS notification | Enabled by default (`no_desktop: true` to disable) |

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
* **Config policy**: set `policy.allowed_channels` or `policy.disabled_channels` (e.g. `["telegram", "ntfy"]`) in `notify.json`.

## Telegram Two-Way Control & TOTP 2FA
Run `hloop notify setup telegram` to pair your private chat with a one-time code, and `hloop notify service install` to keep the listener running.

Send `/help` in Telegram for the full grouped command list, or `/projects` to switch projects via inline buttons.

### Optional 2FA Step-Up Authentication (RFC 6238 TOTP)
When `totp.enabled` is `true` in `notify.json`:
* Read-only commands (`/status`, `/tasks`, `/show`, `/blockers`, `/decisions`, `/ideas`, `/lessons`, `/projects`, `/use`, `/help`) remain immediately accessible.
* High-impact commands and buttons (`/run`, `/pause`, `/resume`, `/review`, `/approve`, `/discard`, `/decide`, `/add`, `/answer`) require `/unlock <6-digit-code>` first (default 15-minute unlock window).
* **Brute-force protection**: 5 consecutive failed `/unlock` attempts lock `/unlock` for 15 minutes.
* All remote commands and unlock attempts are recorded in `.loop/audit.jsonl`.
