# Notifications and remote control

`hloop` can push project events to multiple channels and supports two-way remote control from your phone or team chat (Telegram, Slack, Discord, and Microsoft Teams).

## Supported channels

| Channel | Modes | Setup command | Remove command |
|---|---|---|---|
| **Slack** | 1-way webhook or 2-way bot (App Manifest / Socket Mode) | `hloop notify setup slack [--bot]` | `hloop notify off slack` |
| **Discord** | 1-way webhook or 2-way bot | `hloop notify setup discord [--bot]` | `hloop notify off discord` |
| **Microsoft Teams** | 1-way webhook or 2-way Entra ID SSO (Device Code) | `hloop notify setup teams [--sso]` | `hloop notify off teams` |
| **Generic Webhook** | JSON POST + optional HMAC-SHA256 (`X-Hloop-Signature-256`) | `hloop notify setup webhook` | `hloop notify off webhook` |
| **Telegram** | 2-way chat & inline buttons | `hloop notify setup telegram` | `hloop notify off telegram` |
| **ntfy** | 1-way push alerts | `hloop notify setup ntfy` | `hloop notify off ntfy` |
| **Desktop** | Local OS notification (enabled by default) | — | `hloop notify off desktop` |

Switch Slack, Discord, or Teams between 1-way alerts and 2-way control at any time:

```sh
hloop notify mode slack|discord|teams 1-way|2-way
```

Inspect, test, or disable channels:

```sh
hloop notify status           # active channels, 2FA, policy, and service state
hloop notify test             # send a test alert to all configured channels
hloop notify off all          # disable all channels
hloop notify listen           # run all configured 2-way listeners (Telegram, Slack, Discord)
hloop notify service install  # keep the chat listener running at login/boot
```

## Two-way bot setup notes

- **Slack (`--bot`)**: Use the 1-click App Manifest link printed during setup, install the app to your workspace (`xoxb-...` token), and `/invite @<bot-name>` to the target channel. Find your Member ID (`U...`) in your Slack profile and Channel ID (`C...`) in channel details.
- **Discord (`--bot`)**: Create a bot at `https://discord.com/developers/applications`, enable **Message Content Intent** under Bot settings, and invite it with **View Channels**, **Read Message History**, and **Send Messages**. Enable Discord **Developer Mode** to copy your numeric User ID and numeric Channel ID (not the channel name).
- **Teams (`--sso`)**: Register an Entra ID app with public client flows enabled and delegated Graph permissions (`ChannelMessage.Read.All`, `ChannelMessage.Send`, `Team.ReadBasic.All`, `Channel.ReadBasic.All`).
- **Telegram**: Create a bot with `@BotFather`, paste the token, open the pairing link, and press Start. Pairing uses a one-time code and binds one Telegram user in one private chat.

## Two-way chat commands

| Command | Does |
|---|---|
| `/help` | grouped list of all commands |
| `/status` | where things stand (with Run / Pause / Resume buttons on Telegram) |
| `/tasks` | current and next tasks |
| `/show [T5]` | a task's criteria, status and verification |
| `/add <task>` | propose a task (held for approval unless `remote_tasks` is `auto`) |
| `/note <text>` | steering note for the next turn (held for approval by default) |
| `/idea <text>` | park an idea (never runs) |
| `/ideas`, `/lessons` | list them; lessons proposed by agents can be approved remotely |
| `/blockers` | open blockers |
| `/answer B2 <text>` | answer a blocker (or reply to the alert); the loop resumes |
| `/decisions`, `/decide D1 <text>` | open decisions, resolve one |
| `/approve <id>`, `/discard <id>` | proposed task (T), held note (N), proposed lesson (L), idea (I: approve promotes it to a task) |
| `/run`, `/pause`, `/resume`, `/review` | control the loop |
| `/projects`, `/use <name>` | switch project |
| `/unlock <6-digit-code>` | unlock high-impact commands when TOTP 2FA is enabled |

## Single-user lock, RBAC & self-hosted relay

Slack, Discord, and Teams bots lock to your **immutable platform User ID** (`U...`, numeric Snowflake, or Entra `oid`) by default — never display names. Grant team access explicitly with roles (`viewer`, `approver`, `admin`):

```sh
hloop notify role set slack U012AB3CD approver
hloop notify role list
hloop notify role remove slack U012AB3CD
```

To share **one** workspace bot across multiple developers' laptops, run the self-hosted relay (`docs/SELF_HOSTED_RELAY.md`):

```sh
hloop relay serve [--listen :8787] [--token env:HLOOP_RELAY_TOKEN] [--users-file users.json]
hloop relay connect --url https://... --token env:HLOOP_RELAY_TOKEN --user slack:U012AB3CD
hloop relay status
```

## 2FA step-up auth, policies & secrets

- **TOTP 2FA**: `hloop notify totp setup [--window 15]` (plus `disable` / `status`). Read-only commands stay open; high-impact commands require `/unlock <code>`. Five consecutive failures lock `/unlock` for 15 minutes. All remote commands are logged to `.loop/audit.jsonl`.
- **Corporate channel policy**: `hloop notify policy allow|disable|clear|show`, or set `HLOOP_ALLOWED_CHANNELS=slack,teams` in the environment (highest priority).
- **No plaintext secrets**: Any token, webhook URL, or secret field in `~/.config/harness-loop/notify.json` accepts `env:VAR_NAME`. `hloop` strips `HLOOP_*` notification/2FA env vars before launching AI agent subprocesses.

## Which events notify you

`hloop config set notify_events blocker,complete,rate_limited,error,review,digest,check`

| Event | When |
|---|---|
| `blocker` | the loop needs you |
| `complete` | all tasks done |
| `rate_limited` | quota used up; when it will retry |
| `error` | repeated failures or a setup problem |
| `review` | a reviewer's verdict |
| `digest` | summary at the end of a run |
| `check` | hloop rejected a finish, or a guardrail detector fired |
