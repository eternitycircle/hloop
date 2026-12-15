# Configuration & Setup

## Global Setup (`hloop setup`)
Configure your default harness, model tier, and default extra agents once for all new projects:

```bash
# Interactive setup wizard
hloop setup

# Or non-interactive
hloop setup --adapter agy --tier standard --agents reviewer --sandbox bwrap

# Inspect current global defaults
hloop setup --show
```

Global defaults are stored in `~/.config/harness-loop/defaults.json` (`0600`) and automatically inherited by `hloop init`.

### Per-Project Setup
To update an existing project's harness, model tier, or agents in `.loop/config.json`:

```bash
hloop setup --project --adapter agy --tier standard
hloop setup --project --show
```

## Project Settings (`hloop config`)
Inspect or update `.loop/config.json` settings directly:

```bash
hloop config show
hloop config set tdd on
hloop config set max_turns_per_run 25
hloop config set max_budget_usd 5.00
```

### Budget Tracking (`hloop budget`)
Set `max_budget_usd` (0 disables) to stop the loop once cumulative spend reaches your cap. Spend is parsed strictly from structured JSON output using the adapter's declared `cost_json_key` (never scraped from free-text prose). If your adapter does not declare `cost_json_key`, `hloop` warns that `max_budget_usd` is not enforced automatically.

```bash
hloop budget status
hloop budget reset
```

### Sandbox Isolation
Isolate AI harness execution so the agent only sees the repository worktree:

```bash
hloop config set sandbox.mode docker        # none | docker | bwrap
hloop config set sandbox.image hloop-sandbox:latest
hloop config set sandbox.network none       # none | bridge
hloop config set sandbox.skip_permissions false  # true | false (allow --dangerously-skip-permissions)
hloop config set sandbox.env "ANTHROPIC_API_KEY,OPENAI_API_KEY"  # extra env vars passed into sandbox
hloop config set sandbox.mounts "/opt/tools:ro"                  # extra /abs/path:ro|rw mounts
```

`sandbox.mounts` refuses paths that overlap `~/.config/harness-loop` (including via symlinks) and warns on `~/.ssh`, `~/.aws`, and `~/.gnupg`. Sandboxes mount `.git/config`, `.git/config.worktree`, and `.git/hooks` (including worktree/submodule `gitdir`/`commondir`) read-only. Run `hloop doctor` to execute the built-in sandbox self-test (verifies command execution, trust-store isolation, read-only rootfs, non-root UID, `.git` read-only protection, and warns when `sandbox.network` is not `none`).

### Path-Scope Guardrails
Restrict which repository paths an agent is allowed to modify:

```bash
hloop config set guard.allowed_paths "internal/,cmd/"
hloop config set guard.denied_paths ".github/,internal/store/trust.go"
hloop config set guard.path_scope block     # block | notify | off
```

## Audit Logging
Security-relevant actions (remote commands, 2FA unlocks, and denials) are appended as structured JSONL to `.loop/audit.jsonl` (or `~/.config/harness-loop/audit.jsonl`) with `0600` permissions.

## Local Integrations & Helpers
* **Local Web UI**: `hloop ui [--listen 127.0.0.1:8788]` serves a read-only Kanban dashboard and `/api/status` JSON strictly on loopback (with DNS-rebinding `Host` validation and CSP headers).
* **GitHub Integration**: `hloop github import [--label <label>] [--limit 10] [--allow-author <login>] [--all-authors]` imports open issues via `gh` as `proposed` (always requiring human approval regardless of `remote_tasks`), filters to repository owners or `github.trusted_authors` in `.loop/config.json` by default, caps and sanitizes titles/bodies, and deduplicates by issue URL; `hloop github pr [--draft] [--base main]` opens a PR.
* **MCP Server**: `hloop mcp serve` exposes read-only `hloop_status` and `hloop_tasks` over stdio JSON-RPC 2.0.
* **Worktrees**: Isolated git worktree helpers (`internal/engine/worktree.go`) are available at the engine layer.
