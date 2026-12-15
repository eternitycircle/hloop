# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.8.0] - 2026-12-14

### Added
- **Zero-config `hloop run "<prompt>"`**: Auto-detects your harness and test gate (`go.mod`, `package.json`, `pyproject.toml`, `pytest.ini`, `Cargo.toml`), initializes and trusts `.loop/`, creates a `hloop/quick-<timestamp>` branch if on `main` or `master`, and queues and runs the task in one command.
- **`hloop doctor --fix`**: Automatically adds a detected test gate and enables `bwrap` or `docker` sandboxing when available while preserving trust; blocked for agent subprocesses (`HLOOP_AGENT`).
- **Local loopback-only Kanban Web UI (`hloop ui`)**: Zero-dependency dashboard on `127.0.0.1:8788` (`/`, `/api/status`) with loopback bind enforcement, DNS-rebinding `Host` check, `Content-Security-Policy` (`frame-ancestors 'none'`), `X-Content-Type-Options: nosniff`, and HTML escaping.
- **GitHub issue import and PR creation (`hloop github import|pr`)**: Import open GitHub issues (`--label`, `--limit` 1–100, respecting `remote_tasks` approval policy with title deduplication) and open pull requests (`--draft`, `--base`) via `gh`.
- **Read-only stdio MCP server (`hloop mcp serve`)**: JSON-RPC 2.0 stdio MCP server exposing `hloop_status` and `hloop_tasks` for IDEs and external agents.
- **Sandbox `sandbox.env`, `sandbox.mounts`, and `hloop doctor` self-test**: Configure explicit environment allowlists and validated extra mounts (`/abs/path:ro|rw`, refusing `ConfigHome` and warning on `~/.ssh`, `~/.aws`, `~/.gnupg`), and verify sandbox isolation via `hloop doctor`.
- **Setup sandbox flags**: Added `--sandbox <docker|bwrap|none>` and `--skip-permissions` flags and interactive prompts to `hloop setup` (global and `--project`).
- **Internal worktree and budget helpers**: Added isolated git worktree helpers (`internal/engine/worktree.go`) and cost/budget helpers (`store.ParseCostUSD`, `store.BudgetExceeded`).

### Changed
- **Engine wiring**: Wired `sandbox.mode` execution wrapping and `guard.path_scope` (`guard.allowed_paths`/`guard.denied_paths`) post-turn detection directly into the loop engine.
- **Relay listen default**: `hloop relay serve` now defaults to loopback `127.0.0.1:8787` instead of `:8787` and supports native `--tls-cert` and `--tls-key`.

### Security
- **Sandbox `.git` protection & hardened host `git` invocations (Round 2 W1):** A sandboxed agent could previously write `core.fsmonitor` or hooks into `.git/config` / `.git/hooks`, causing `hloop`'s own host `git` commands to execute attacker commands outside the sandbox. `bwrap` and `docker` sandboxes now bind `.git/config` and `.git/hooks` (including worktree/submodule `gitdir`/`commondir`) read-only, all non-test `git` calls route through a single hardened helper (`store.GitCommand` with `core.fsmonitor=false`, `core.hooksPath=<DevNull>`, `protocol.ext.allow=never`, and `--no-ext-diff --no-textconv`), and `hloop doctor` verifies `.git` protection inside the sandbox.
- **Scrubbed gate environments & race-free PATH resolution (Round 2 W2):** `RunGate` previously passed the full host environment (including `HLOOP_*` notification, relay, and TOTP secrets) to gate commands and mutated process-wide `PATH` via `os.Setenv`. Gates now use `adapter.SanitizeAgentEnv` (also stripping `HLOOP_RELAY_*`) and resolve `PATH` without mutating process state.
- **Untrusted GitHub issue import hardening (Round 2 W3):** `hloop github import` now always creates imported issues as `proposed` regardless of `remote_tasks`, filters by `github.trusted_authors` / `--allow-author` (with `--all-authors` marking untrusted authors), strips NUL/control characters, caps titles (200 chars) and bodies (4000 chars), separates `gh` stdout/stderr, and deduplicates by issue URL.
- **Structured-only budget tracking & `hloop budget` command (Round 2 W4):** Replaced free-text cost scraping (which could be spoofed by agent prose and missed JSON output) with `store.ParseStructuredCostUSD` gated on an adapter's declared `cost_json_key`. Added warnings when `max_budget_usd` is set on adapters without a cost source, plus `hloop budget status` and audit-logged `hloop budget reset`.
- **Relay trusted-proxy throttling & auth-before-decode (Round 2 W5):** Added `--trusted-proxy <CIDR[,CIDR...]>` to `hloop relay serve` (using the right-most untrusted `X-Forwarded-For` entry only when the connection comes from a trusted proxy) so one client's auth failures behind a reverse proxy cannot lock out other clients, and moved `/v1/reply` authentication ahead of JSON body decoding.
- **Relay reply ownership, random request IDs, and bounded memory**: `hloop relay serve` now generates 16-byte `crypto/rand` hex request IDs (ignoring client-supplied IDs), requires `/v1/reply` to match the authenticated owner of the pending request (single-use, returning `404` on mismatch), and bounds in-memory relay queues.
- **Relay transport enforcement and auth throttling**: `hloop relay serve` warns when binding non-loopback without TLS and throttles failed authentication (10 failures per 5 minutes per remote IP returns `429`, ignoring `X-Forwarded-For`). `hloop relay connect` refuses non-loopback `http://` URLs unless `--allow-insecure-http` is passed.
- **Canonical `v2:` trust fingerprint with legacy migration**: `Fingerprint()` reads each file once and computes a length-prefixed `v2:<hex>` SHA-256 digest, resolves symlinks for trust keys, and rejects symlinks escaping `.loop/`. Existing bare-hex entries in `trust.json` remain trusted and upgrade transparently to `v2:` on first check.
- **TOTP `/note` gating and replay protection**: `/note` now requires an unlocked 2FA session when TOTP is enabled, and `/unlock` atomically records `last_totp_step` so a valid code cannot be replayed within its 30-second window; replayed codes count toward the 5-failure lockout and are audited as `denied`.
- **Hardened `docker` and `bwrap` sandboxes**: Docker mode adds `--init`, `--cap-drop ALL`, `--security-opt no-new-privileges`, `--read-only`, `--tmpfs /tmp`, `--pids-limit 256`, and Unix `--user <uid>:<gid>`; `bwrap` mode adds `--ro-bind-try /lib64` and `/sbin`, `--proc /proc`, `--dev /dev`, `--tmpfs /tmp`, `--new-session`, `--unshare-ipc`, `--unshare-uts`, `--clearenv` with an allowlist, and read-only `HLOOP_BIN` bind mounting. Symlinks are resolved during `sandbox.mounts` validation.
- **CLI hardening**: Blocked `HLOOP_AGENT` from running `doctor --fix`, `github`, `ui`, and `mcp`, added flag-injection checks for `github` (`--label`, `--base`) and `RemoveWorktree`, and enforced containment inside `.loop/worktrees/`.

## [0.7.0] - 2026-12-14

### Added
- **Unified `hloop setup` command**: configure default harness, model tier, and extra agents globally (`~/.config/harness-loop/defaults.json`) or per project (`--project`); `hloop init` inherits global defaults automatically.
- **Multi-channel notifications and two-way remote control**: added Slack (`--bot` 1-click App Manifest / Socket Mode or webhook), Discord (`--bot` or webhook), Microsoft Teams (`--sso` Entra ID Device Code Flow or webhook), and HMAC-SHA256 signed generic webhooks, plus `hloop notify mode <channel> 1-way|2-way`, `hloop notify off [channel|all]`, and corporate channel allowlist/denylist (`hloop notify policy` / `HLOOP_ALLOWED_CHANNELS`).
- **Immutable-ID RBAC and single-user lock**: `hloop notify role set|list|remove` (`viewer`, `approver`, `admin`) keyed on permanent platform User IDs; bots lock to the single paired owner by default.
- **Self-hosted multi-user relay (`hloop relay`)**: lightweight zero-dependency router (`hloop relay serve [--users-file]`, `hloop relay connect`, `hloop relay status`) with per-user token isolation so teams can share one workspace bot across separate laptops.
- **TOTP 2FA step-up authentication**: pure-stdlib RFC 6238 TOTP (`hloop notify totp setup|disable|status`, `/unlock <code>`) with terminal QR code rendering, grouped manual key, 6-digit setup verification, and a 5-attempt 15-minute brute-force lockout for high-impact remote commands and inline buttons.
- **Sandbox execution wrapping**: `docker` and `bwrap` sandbox modes (`hloop config set sandbox.mode|image|network|skip_permissions`).
- **Path-scope guardrails and structured audit logging**: `guard.allowed_paths`, `guard.denied_paths`, and `guard.path_scope` (`block`, `notify`, `off`), plus `0600` JSONL audit logging in `.loop/audit.jsonl`.
- **Telegram bot UX**: grouped platform-neutral `/help` with descriptions for every command, plus inline project-switch buttons on `/projects`.
- **Inline CLI help summaries**: added subcommand and flag summaries for `setup`, `notify`, `relay`, and `config`.

### Changed
- **Antigravity (`agy`) adapter**: added interactive mode (`-i {prompt}`) and model tiers (`--model`), verified end-to-end on Linux with `agy 1.5.30`.
- **Go toolchain**: aligned `go.mod` and CI workflows on Go 1.24 (and updated CI macOS runner to `macos-15`).
- **Live config reload**: `Bot.Listen` live-reloads `notify.json` so TOTP, policy, and role changes take effect without restarting the listener.

### Fixed
- Display and dispatch two-way Slack/Discord/Teams bot and SSO channels alongside webhooks in `hloop notify status` and `hloop notify test`.
- Treat drive-relative and rooted archive paths on Windows as outside the export directory during gate archive extraction.

### Security
- **Sandbox `.git` protection & hardened host `git` invocations (Round 2 W1):** A sandboxed agent could previously write `core.fsmonitor` or hooks into `.git/config` / `.git/hooks`, causing `hloop`'s own host `git` commands to execute attacker commands outside the sandbox. `bwrap` and `docker` sandboxes now bind `.git/config` and `.git/hooks` (including worktree/submodule `gitdir`/`commondir`) read-only, all non-test `git` calls route through a single hardened helper (`store.GitCommand` with `core.fsmonitor=false`, `core.hooksPath=<DevNull>`, `protocol.ext.allow=never`, and `--no-ext-diff --no-textconv`), and `hloop doctor` verifies `.git` protection inside the sandbox.
- **Scrubbed gate environments & race-free PATH resolution (Round 2 W2):** `RunGate` previously passed the full host environment (including `HLOOP_*` notification, relay, and TOTP secrets) to gate commands and mutated process-wide `PATH` via `os.Setenv`. Gates now use `adapter.SanitizeAgentEnv` (also stripping `HLOOP_RELAY_*`) and resolve `PATH` without mutating process state.
- **Untrusted GitHub issue import hardening (Round 2 W3):** `hloop github import` now always creates imported issues as `proposed` regardless of `remote_tasks`, filters by `github.trusted_authors` / `--allow-author` (with `--all-authors` marking untrusted authors), strips NUL/control characters, caps titles (200 chars) and bodies (4000 chars), separates `gh` stdout/stderr, and deduplicates by issue URL.
- **Structured-only budget tracking & `hloop budget` command (Round 2 W4):** Replaced free-text cost scraping (which could be spoofed by agent prose and missed JSON output) with `store.ParseStructuredCostUSD` gated on an adapter's declared `cost_json_key`. Added warnings when `max_budget_usd` is set on adapters without a cost source, plus `hloop budget status` and audit-logged `hloop budget reset`.
- **Relay trusted-proxy throttling & auth-before-decode (Round 2 W5):** Added `--trusted-proxy <CIDR[,CIDR...]>` to `hloop relay serve` (using the right-most untrusted `X-Forwarded-For` entry only when the connection comes from a trusted proxy) so one client's auth failures behind a reverse proxy cannot lock out other clients, and moved `/v1/reply` authentication ahead of JSON body decoding.
- Added `env:VAR` secret indirection for notification, relay, and 2FA credentials in `notify.json`, and automatic stripping of `HLOOP_*` secret environment variables from agent subprocesses.
- Added per-user Bearer token isolation (`--users-file`) to `hloop relay serve`, webhook URL scrubbing in error logs, and HTTP timeouts on outbound notification requests.
- Hardened tar archive extraction with a 256 MiB per-file cap (`G110`) and tightened adapter and scheduler file/directory permissions (`0600` / `0750`).

## 0.6.0

### Added
- **`hloop release [VERSION]`**: one command for when the work is done. It does the following, in order:
  - **Checks:** nothing in progress, no open blockers, nothing uncommitted outside `.loop/`, every gate passing on the code as it is now. Unfinished tasks stop the release unless `--allow-pending`.
  - **Brief:** writes a factual release brief (`.loop/release/brief-v<version>.md`). It covers everything since the previous release, or the whole project the first time: tasks with criteria and verification, decisions, open decisions, review findings, lessons, answered blockers, commits, files, and the docs that already exist.
  - **Writing:** runs the technical writer.
  - **Verification:** checks that the release notes exist and the changelog has the version.
  - **Recording:** commits the documents, records the release, and adds an optional `--tag` (annotated, never pushed).
  - Also: `--dry-run`, `--bump major|minor|patch` (from the last release or the highest `vX.Y.Z` tag; 0.1.0 the first time), `--no-commit`, `-i`, `release list`, `release notes [VERSION]`.
- **The technical writer and support agent** (`tech-writer`) writes the documents industry practice expects with a release:
  - release notes per version (`docs/releases/v<version>.md`);
  - `CHANGELOG.md` in the Keep a Changelog format with Semantic Versioning;
  - user and developer documentation organised by the Diátaxis framework: README, INSTALL, GETTING_STARTED (tutorial), how-to guides, reference, TROUBLESHOOTING with FAQ, UPGRADING when needed, DEVELOPER (architecture, setup, build, test, release), CONTRIBUTING and SECURITY when they apply, and a docs index.
  It verifies commands against the code, never invents features, and leaves `[[FILL]]` where only you can answer.
- **`docs` agent mode:** an agent may change only `docs/`, the project's root `*.md` files and `.loop/`; anything else is reverted and reported.
- Releases appear in `PROGRESS_LOG.md` (a Releases table and the timeline). New reference page: `hloop docs releases`.
- `hloop agent add NAME --role tech-writer` (docs mode) to give the writer its own harness or tier permanently.

### Fixed
- Found while testing: a `docs`-mode agent would first have been held to the stricter loop-only scope. Exactly one guard now applies per agent.

## 0.5.0

### Added
- **`PROGRESS_LOG.md`**: the complete, never-trimmed history, generated from the ledger. It lists every finished task (commit, how hloop verified it, link to its report) and skipped tasks, plus a dated timeline of everything: tasks queued, finishes rejected (with the reason), finishes, blockers raised and answered, reviews, guardrail events, ideas and lessons. PROGRESS.md stays small because agents read it every turn, and it points here.
- **`hloop spec --project [-i]`**: the spec flow for the whole project. It writes or revises the PRD, guardrails, CURRENT.md and the first milestones, interviewing you (`-i`) or working unattended from the repo. `hloop init --ai` now uses the same path, so the interview is guarded like every other agent.
- **`--from <file|folder>`** (repeatable) on `spec`, `spec --project` and `init --ai`: hands the agent your raw material first (notes, PDFs, research, wireframes). The agent reports what it took from each source and which conflicts it found. Secret-like files are refused.
- **`hloop tour`**: an interactive walkthrough on a throwaway demo project, rerunnable (`--step N`, `--list`, `--keep`). It runs real hloop commands, including a real loop, with a built-in demo agent instead of an AI. It never touches your projects, registry, trust records or phone settings.
- **`hloop docs [topic]`**: twelve reference pages built into the binary (also in `docs/reference/`), plus `docs find <word>`, `docs --all`, `docs --export DIR`, and `hloop help <command>`.
- **`hloop skill install --agents-md`**: a clearly marked hloop section in the repo's `AGENTS.md` (the cross-tool standard most harnesses read) and `CLAUDE.md`, pointing any session at `.loop/`. Content outside the markers is preserved; reruns update the block.
- `rejections` on tasks: every failed check of every rejected finish is kept for the log and the report.

### Changed
- **`PROJECT_SCOPE.md` is now `PRD.md`**, a Product Requirements Document. The template adds goals and non-goals, functional and non-functional requirements, and success metrics. Projects that still have `PROJECT_SCOPE.md` keep working; `hloop init --upgrade` renames it.
- **Feature specs use the Spec Kit / Kiro folder layout:** `specs/<feature>/spec.md` (with a new User stories section and optional `design.md`). hloop generates `specs/<feature>/tasks.md` from the ledger. 0.4.0 flat specs (`specs/<feature>.md`) keep working.
- The interviewer prompt became the project definer, which works with or without a human. The architect profile writes into `specs/<name>/spec.md`.
- `init --upgrade --refresh-prompts` also refreshes the interviewer and adopter prompts and installed built-in profiles.
- `adopt` discovery recognises existing PRD, product, brief and spec documents.

### Fixed
- Agents can now run `hloop init --verify`, which the interviewer and adopter prompts tell them to do. It had been refused since 0.3.0. Every other use of `init` stays human-only.
- Agents may read `hloop docs` but not `--export` files with it.
- `spec check` no longer repeats a warning when a task mentions the same open decision more than once.

## 0.4.0

The theme of this release: hloop no longer takes an agent's word that work is done, and defining the work borrows from spec-driven development (SpecSpark's discovery → spec → implement → independent check).

### Added
- **Acceptance criteria on tasks.** Must / Should / Could, each a statement plus how it is verified (`--ac "statement :: how verified"`). Agents must mark every Must criterion `pass` with evidence before `task done` is accepted. Criteria are fixed once work starts; only the human can amend (recorded with the old text and a reason). A planning agent may revise criteria of a task nobody has started.
- **Gates** (`hloop gate add|list|remove|run`): commands hloop runs itself when an agent marks a task done. A failure reopens the task and tells the agent's next turn why; repeated failures become a blocker. `--where export` runs the gate on a clean `git archive` of HEAD to catch uncommitted test inputs. Gates are part of the approved (trusted) configuration.
- **Red/green proof** (`hloop config set tdd on`, `hloop task red`): code tasks must record a tests-only commit; hloop proves on clean copies that the gates fail there and pass at the end.
- **Guardrail detectors** after every turn of a write-mode agent: history rewrite (default block), commits on protected branches (notify), dependency manifest/lock changes (notify), mass deletions (notify). Configurable with `guard.*` settings.
- **`.loop/GUARDRAILS.md`**: four approval tiers plus project-specific boundaries and stop conditions. Human-owned and fingerprinted: an agent editing it stops the loop until `hloop trust`.
- **`.loop/CURRENT.md`**: a short state snapshot the builder rewrites (never appends) every turn.
- **Completion reports** in `.loop/reports/<task>.md`, generated by hloop: criteria and evidence, gate and red/green results, detectors, commits, files, reviews. `hloop task report`.
- **`hloop spec`** (`-i` to be interviewed, `--task` for an existing task): a spec-writer agent writes `.loop/specs/<name>.md` with fixed sections (problem, out of scope, behaviour, field mapping, test boundaries, stop conditions, tasks, open questions) and queues tasks with criteria. **`hloop spec check`**: a deterministic lint for missing or vague criteria, criteria with no way to verify them, missing specs, unanswered `[[FILL]]`s, and tasks that depend on open decisions. It feeds `init --verify` and `doctor`.
- **Ideas** (`hloop idea`, `/idea`): a parking lot that never runs until promoted.
- **Lessons** (`hloop lesson`): durable facts injected into every agent turn; agent-proposed lessons wait for human approval.
- **Model tiers** per agent (`fast`, `standard`, `critical`; `hloop agent tier`, `--tier`); built-in mapping for Claude Code (haiku, sonnet, opus); adapters may define `"tiers"`.
- **`retrospective`** agent profile; tiers on all built-in profiles.
- **`hloop skill install`**: writes an Agent Skill (`.claude/skills/hloop`, `.agents/skills/hloop`) so interactive Claude Code / Codex sessions can drive hloop.
- **`hloop init --upgrade [--refresh-prompts]`** for projects made by an older version.
- Phone: `/show`, `/idea`, `/ideas`, `/lessons`; `/approve` and `/discard` also handle lessons (L) and ideas (I).
- Notification event `check` (rejected finishes, guardrail alerts).
- `init` offers the detected test command as the first gate.

### Changed
- Builder, reviewer, planner, interviewer and adopter prompts rewritten around criteria, gates, GUARDRAILS.md and CURRENT.md. Reviewers are given the criteria of each task they review and told to judge them independently.
- The `architect` profile writes criteria and a spec-shaped plan.
- `PROGRESS.md` keeps the last 10 finished tasks (`hloop task list --all` for the rest).
- `trust --show` lists gates and points at GUARDRAILS.md.

### Compatibility
- 0.3.0 `.loop/` folders load unchanged (all new fields are optional) and stay approved; the trust fingerprint is the same for a project without GUARDRAILS.md.
