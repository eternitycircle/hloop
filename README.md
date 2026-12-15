# hloop

**Supervise autonomous coding agents with any CLI harness.**

`hloop` is a single static Go binary (zero third-party dependencies) that owns your project definition (`.loop/`), task ledger, acceptance criteria, verification gates, guardrails, scheduling, and notifications—while letting you plug in any AI coding harness (**Antigravity `agy`**, **Claude Code**, **Codex CLI**, **OpenCode**, **Gemini CLI**, **Copilot CLI**, **Cursor**, **Devin**, **Muse**, **OpenClaw**, or your own CLI).

---

## Install

**macOS / Linux:**
```bash
curl -fsSL https://raw.githubusercontent.com/eternitycircle/hloop/main/scripts/install.sh | sh
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/eternitycircle/hloop/main/scripts/install.ps1 | iex
```

**From source (Go 1.24+):**
```bash
go build -o ~/.local/bin/hloop ./cmd/hloop
```

See [docs/INSTALL.md](docs/INSTALL.md) for checksums, offline installs, and PATH setup.

---

## Quick Start

**Zero-config (one command):**
```bash
hloop run "fix the failing tests"
```
Auto-detects your harness and test gate (`go.mod`, `package.json`, `pyproject.toml`, `pytest.ini`, `Cargo.toml`), initializes `.loop/`, creates a throwaway `hloop/quick-*` branch whenever you are not already on an `hloop/*` branch, and runs the loop.

**Full setup:**
```bash
# 1. Configure your default harness, model tier, sandbox, and agents once
hloop setup

# 2. Initialize a new project (or `hloop adopt` an existing repo)
hloop init

# 3. Define a feature with acceptance criteria and run the loop
hloop spec "add dark mode" -i
hloop run
```

Helpful local commands: `hloop doctor --fix` (auto-remediate setup issues), `hloop ui` (loopback Kanban dashboard on `127.0.0.1:8788`), `hloop github import|pr` (GitHub issues & PRs via `gh`), `hloop mcp serve` (stdio MCP server), and `hloop budget status|reset` (structured spend tracking).

New to `hloop`? Run `hloop tour` for a guided walkthrough on a throwaway project, or `hloop docs` to read the built-in reference offline.

---

## Documentation

See [docs/README.md](docs/README.md) for the full documentation index.

| Guide | What it covers |
| :--- | :--- |
| [Getting Started](docs/GETTING_STARTED.md) | Step-by-step tutorial from install to your first verified loop |
| [Reference](docs/reference/01-overview.md) | Full 13-part reference (also built into the binary via `hloop docs`) |
| [Configuration & Setup](docs/CONFIGURATION.md) | `hloop setup`, `hloop config`, sandbox isolation (`docker`/`bwrap`), path-scope guardrails, and audit logs |
| [Harness Adapters](docs/ADAPTERS.md) | Supported harnesses (`agy`, Claude Code, Codex, etc.), model tiers, and adding custom CLIs |
| [Notifications & Remote Control](docs/NOTIFICATIONS.md) | Slack, Discord, Microsoft Teams, signed webhooks, Telegram two-way bot, TOTP 2FA, RBAC, and corporate channel policy |
| [Self-Hosted Multi-User Relay](docs/SELF_HOSTED_RELAY.md) | Run one shared workspace bot (`hloop relay`) for 2–3 developers or an entire organization |
| [Troubleshooting & FAQ](docs/TROUBLESHOOTING.md) | Common errors, causes, fixes, and frequently asked questions |
| [Security Model](SECURITY.md) | Threat model, trust fingerprinting, secret scrubbing, and hardening checklist |
| [Installing](docs/INSTALL.md) | Release archives, checksums, and building from source |
| [Migrating](docs/MIGRATING.md) | Upgrading from `antigravity-harness` or `harness-runner` |
| [Developer Guide](docs/DEVELOPER.md) | Architecture, repository layout, building, testing, and releasing |
| [Publishing](docs/PUBLISHING.md) | Release workflow and tagging |

---

## Release Notes

* **[v0.8.2](docs/releases/v0.8.2.md)** — Sandbox `.git` protection & hardened host `git` calls, scrubbed gate environments, untrusted GitHub issue import hardening, structured-JSON-only budget tracking (`max_budget_usd`, `hloop budget status|reset`), relay `--trusted-proxy` throttling, CI/release supply-chain hardening with build provenance attestation, and Windows lock-file retries.
* **[v0.8.0](docs/releases/v0.8.0.md)** — Zero-config `hloop run "<prompt>"`, `hloop doctor --fix`, loopback Kanban Web UI (`hloop ui`), GitHub issue/PR commands (`hloop github`), read-only stdio MCP server (`hloop mcp serve`), and security hardening across sandboxes, trust `v2:`, TOTP replay protection, and relay transport/ownership.
* **[v0.7.0](docs/releases/v0.7.0.md)** — First formal release: `agy` and Claude Code verified, `hloop setup`, Slack/Discord/Teams/signed webhooks, self-hosted relay, corporate channel policy, TOTP 2FA with brute-force lockout, sandbox mode, path-scope guardrails, and JSONL audit logging.
* **[Full Changelog](CHANGELOG.md)** — Complete release history from `0.4.0` through `0.8.2`.

---

## Verification Status

* **Verified harnesses**: **Antigravity (`agy` 1.5.30)** and **Claude Code** verified end-to-end on Linux.
* **Tests**: 171 top-level unit and end-to-end tests passing across all 8 Go packages (`go test ./...`, `go vet ./...`, zero third-party dependencies).
* **Static analysis**: `govulncheck` (0 third-party vulnerabilities) and `gosec` triaged and hardened.
* **Not yet verified on real hardware/accounts**: Cursor, Devin, Muse, OpenClaw adapters; macOS and Windows runtime execution (cross-compiled and vetted).

---

## License

MIT — see [LICENSE](LICENSE).
