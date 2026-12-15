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

`sandbox.mounts` refuses paths that overlap `~/.config/harness-loop` (including via symlinks) and warns on `~/.ssh`, `~/.aws`, and `~/.gnupg`. Run `hloop doctor` to execute the built-in sandbox self-test (verifies command execution, trust-store isolation, read-only rootfs, and non-root UID).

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
* **GitHub Integration**: `hloop github import [--label <label>] [--limit 10]` imports open issues via `gh` (respecting `remote_tasks`: imported as `proposed` unless `remote_tasks` is `auto`, with deduplication); `hloop github pr [--draft] [--base main]` opens a PR.
* **MCP Server**: `hloop mcp serve` exposes read-only `hloop_status` and `hloop_tasks` over stdio JSON-RPC 2.0.
* **Worktrees & Budgets**: Isolated git worktree helpers (`internal/engine/worktree.go`) and cost/budget helpers (`store.ParseCostUSD`, `store.BudgetExceeded`) are available at the engine/store layer.
