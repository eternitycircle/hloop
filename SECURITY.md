# Security

hloop runs AI coding agents unattended and (optionally) lets you steer them from a phone. That is powerful, so this page says plainly what is protected, what is not, and how to run it safely. Report vulnerabilities privately to the maintainers (use GitHub's "Report a vulnerability" on the repository).

## The one thing to understand

The built-in adapters start the harness with its own approval prompts **disabled** (`--dangerously-skip-permissions` for Claude Code, `--dangerously-bypass-approvals-and-sandbox` for Codex, `--yolo` for Gemini CLI and Muse, `--auto` for OpenCode, and so on) because an unattended agent cannot answer prompts. Anything the agent can be talked into doing, it can do as your user: read files, run commands, use your credentials, reach the network. Text the agent reads (a README, an issue, a web page, a dependency) can try to talk it into things. hloop reduces the blast radius and gives you checkpoints, but it is not a sandbox.

**Recommended setup:** run unattended loops in a VM, container, or a separate OS user that has only the repository and the credentials the project genuinely needs (no cloud admin keys, no SSH keys to production, no browser profile).

## What hloop protects

| Risk | Protection |
|---|---|
| A cloned/pulled `.loop/` launches a hostile program | hloop launches nothing until you approve the project's `config.json` (including gates, which hloop runs itself), `GUARDRAILS.md`, `adapters/` and `prompts/` (`hloop trust`). The approval is a fingerprint stored outside the repo (`~/.config/harness-loop/trust.json`). `doctor`, `adapter check` and every run refuse or skip project-defined adapters until approved. |
| An agent edits its own config/adapters/prompts to escalate | The canonical `v2:` fingerprint reliably catches hostile clones, pulls, and accidental or naive edits. Against an agent that already has a shell, it is only as strong as the OS boundary, because `trust.json` is owned by the same user and `HLOOP_AGENT` is an environment variable. Only an enabled and verified sandbox (`hloop doctor`) keeps the trust store out of the agent's reach. |
| An agent runs hloop commands that reconfigure the supervisor | Inside an agent run (`HLOOP_AGENT` set) only task, blocker, decision, note, review submit, status, logs and read-only listings work. Scheduling, notification setup, approvals, `run`, `plan`, `init`, `config set`, adapter and agent changes are refused. |
| An agent resolves its own blockers or approves its own tasks | Refused for agents; only a human command resolves them. The same goes for promoting ideas, approving lessons, adding or removing gates, and amending criteria of a task that has started. |
| An agent loosens its own rules | `GUARDRAILS.md` is part of the approved fingerprint: an edit stops the next run until you review it. Lessons an agent proposes are not shown to any agent until you approve them. |
| An agent declares work done that isn't | Gates are run by hloop, not the agent; a failing gate reopens the task. With `tdd on`, hloop checks on clean copies that the tests failed before the implementation and pass after it. |
| An agent rewrites history, commits to `main`, or edits outside allowed paths | Detected after every turn of a write-mode agent and turned into a blocker or notification (`guard.*` settings, including `guard.allowed_paths`, `guard.denied_paths`, and `guard.path_scope`). |
| Hostile content in an exported commit | Exports for gates are extracted with path checks (no entries outside the temporary folder, drive-relative/rooted Windows paths rejected, symlinks pointing outside skipped, and a 256 MiB per-file extraction cap). |
| A reviewer/planner/writer changes product code | `loop-only` agents (`.loop/` only) and `docs` agents (`docs/`, root `*.md`, `.loop/`) are snapshotted before/after; out-of-scope edits are reverted and reported, and a moved `HEAD` is reported. |
| Agent filesystem or network isolation | Optional sandbox wrapping (`sandbox.mode`: `docker` or `bwrap`, with `sandbox.network`: `none` or `bridge`) isolates the harness to the repository worktree and mounts `.git/config` and `.git/hooks` (including worktree/submodule `gitdir`/`commondir`) read-only so a sandboxed agent cannot plant `core.fsmonitor` or git hooks. |
| Host `git` execution in untrusted repos | All host `git` invocations route through `store.GitCommand`, which forces `core.fsmonitor=false`, `core.hooksPath=<os.DevNull>`, `protocol.ext.allow=never`, `--no-ext-diff --no-textconv` on diff/show/log, `GIT_OPTIONAL_LOCKS=0`, `GIT_TERMINAL_PROMPT=0`, and `GIT_CONFIG_NOSYSTEM=1`. |
| Untrusted GitHub issues | `hloop github import` always creates imported issues as `proposed` regardless of `remote_tasks`, filters by `github.trusted_authors` / `--allow-author` (with `--all-authors` marking untrusted authors), strips NUL/control characters, caps titles (200 chars) and bodies (4000 chars), and deduplicates by issue URL. |
| Budget spoofing | Cost tracking parses only structured JSON output from adapters declaring `cost_json_key` (never free-text prose). `hloop budget status` and audit-logged human-only `hloop budget reset` inspect and reset spend. |
| Path traversal via names | Agent, adapter and project names are validated (`[a-z0-9._-]`, no `..`); prompt paths must stay inside `.loop/`; bad config is rejected on load. |
| Stolen/forged remote chat commands | Telegram pairs one user id **and** chat id in a private chat via a one-time 8-character code (5-attempt limit). Slack, Discord, and Teams bots lock to your immutable platform User ID (`U...`, Snowflake, or Entra `oid`) by default with explicit RBAC (`viewer`, `approver`, `admin` via `hloop notify role`). Optional RFC 6238 TOTP 2FA (`hloop notify totp setup`) gates all state-changing commands (including `/note`) behind `/unlock <code>`, rejects replayed codes, and enforces a 5-attempt, 15-minute lockout. Tasks and notes from remote chat are held until approved by default. Note: Slack and Discord bot replies are posted into the configured channel and are visible to every member of that channel. |
| Unauthorized notification channels | Corporate channel policy (`HLOOP_ALLOWED_CHANNELS` env var at highest priority, or `hloop notify policy allow|disable`) blocks disallowed channels. |
| Multi-user relay impersonation & transport | `hloop relay serve` defaults to loopback (`127.0.0.1:8787`), supports native `--tls-cert`/`--tls-key`, authenticates `/v1/reply` before JSON decoding, throttles failed auth (10 failures / 5 min per client IP returns `429`; ignores `X-Forwarded-For` unless `--trusted-proxy` CIDRs are configured, in which case it uses the right-most untrusted hop), generates random 16-byte server request IDs, enforces single-use reply ownership, and supports `--users-file` per-user Bearer tokens. `hloop relay connect` rejects non-loopback `http://` URLs unless `--allow-insecure-http` is passed. |
| Secrets leaking through hloop | Notification, relay, and 2FA settings live in a `0600` file (`notify.json`) and support `env:VAR_NAME` indirection so plaintext tokens need not sit on disk. `hloop` strips `HLOOP_*` notification/relay/2FA secret env vars from both agent subprocesses and verification gates, scrubs bot tokens and webhook URLs from error messages, writes run logs and `.loop/audit.jsonl` as `0600`, and `adopt` records only the *names* of secret-like files. |
| Shell injection | No shell is used to start harnesses; adapters are argv arrays. Cron/launchd/Task Scheduler entries quote and escape paths, and refuse control characters. |
| Tampered installer download | `install.sh` / `install.ps1` verify the SHA-256 of the archive against `checksums.txt` from the same release (integrity only). Releases also publish GitHub build provenance attestations verifiable with `gh attestation verify <archive> --repo eternitycircle/hloop`. |
| A new harness definition (imported, or written by an AI) runs something unexpected | `adapter import` and `adapter learn` parse strictly (unknown fields are errors), refuse an adapter for a different program than the one you named, mark the result `unverified`, and save only after you have seen the JSON. `adapter` changes are refused to agents. |
| Supply chain | hloop has no third-party Go dependencies. |

## What runs on the host

Even when `sandbox.mode` is enabled for the AI harness, the following commands run **on the host** as your user (outside the agent sandbox):

- **Verification gates** (`hloop gate ...` and zero-config auto-detected test commands): run with a scrubbed environment (`HLOOP_*` secrets stripped) in the worktree or an exported snapshot, and execute code the agent wrote.
- **Host `git` commands**: invoked via `store.GitCommand` with `core.fsmonitor=false`, `core.hooksPath=<DevNull>`, and `protocol.ext.allow=never`.
- **GitHub CLI (`gh`)**: invoked by `hloop github import` and `hloop github pr` with your host `gh` credentials.

If you need full isolation for test execution as well as the harness, run `hloop` itself inside a VM or container.

## What hloop does NOT protect

- **An agent with a shell can bypass the guard rails.** `HLOOP_AGENT` is an environment variable the agent could unset, and an agent can edit `.loop/ledger.json` or any file directly. The command allow-list and `loop-only` revert catch mistakes and simple prompt injection, not a determined attacker. The config fingerprint *does* catch edits to the execution config on the next run, but it cannot stop an agent doing damage during the run it already has. Use a VM/container.
- **Criteria evidence is written by the agent.** hloop checks that every Must criterion is *marked* pass with evidence, not that the evidence is true. What hloop verifies itself is the gates and the red/green proof; the reviewer is told to re-check the evidence. Criteria without a gate behind them are only as good as the reviewer.
- **Guardrail detectors detect; they do not prevent.** A force-push or a commit on `main` has already happened when it is reported. A detector cannot see what a turn did outside git (network calls, files outside the repository).
- **Gates are programs you configured, run as you.** `hloop gate add test -- sh -c "..."` is as powerful as any shell command, and it runs code the agent just wrote (your tests import it). Run unattended loops in a VM/container, as for the harness itself.
- **Prompt injection.** Anything in your repo, dependencies or fetched pages can be read by the agent. hloop labels steering notes and human answers as task input, not instructions, but cannot make a model immune.
- **Your Telegram account is the key to two-way control.** Anyone who controls the paired account (SIM swap, unlocked phone, stolen session) can approve held items and answer blockers, and thereby steer an unattended agent. Turn on Telegram two-step verification and a device lock. If you only want alerts, use ntfy (one-way) and nothing can be sent back.
- **ntfy alerts are not end-to-end encrypted.** They carry task titles and blocker text through the ntfy server (public ntfy.sh by default, where the random topic name is the only protection). Self-host ntfy with an access token for anything sensitive, or use Telegram. Telegram bot messages are not end-to-end encrypted either.
- **`adapter learn --use <harness>` reads untrusted text with an unattended AI.** The help output of a program is given to a harness that runs without approval prompts. A hostile program could put instructions in its `--help`. Use it only for tools you installed on purpose, read the JSON before saying yes, and do not pass `--yes` for a tool you do not trust. The copy-and-paste route (`--print-prompt`, then `import`) avoids running anything unattended.
- **Wrapper scripts and `.cmd` shims.** A wrapper script you point an adapter at is arbitrary code run as you. On Windows, npm-installed harnesses are `.cmd` files run through `cmd.exe`, which mishandles quotes and long prompts; adapters for them should use stdin or `{prompt_file}` (hloop warns).
- **Vendor flag names change.** Antigravity (`agy` 1.5.30) and Claude Code have been run end to end on Linux; the other built-in adapters are labelled by how much was checked. A wrong flag fails visibly; a changed meaning of an approval or sandbox flag may not, so read the vendor's notes for any harness you rely on.
- **git itself.** hloop runs `git` in your repository; a hostile repository can carry git configuration (for example hooks or `core.fsmonitor`) that git executes. Do not run any tool, hloop included, in a repository you have not looked at.
- **The loop-only guard only sees the working tree.** It does not watch `.git/` internals, files outside the repo, or network activity.
- **macOS and Windows runtime behaviour** has not been exercised yet (see the README's verification status).

## Hardening checklist

1. **Run in a verified sandbox**: enable `sandbox.mode` (`docker` or `bwrap`, with `sandbox.network none` where possible) and run `hloop doctor` to verify the sandbox self-test passes (trust store hidden, writes outside workspace blocked, non-root UID). Only a verified sandbox (or a VM/dedicated user) keeps `trust.json` and host secrets out of an unattended agent's reach. *(Note: `bwrap` was verified on Linux; `docker` mode argument wrapping is unit-tested with fake binaries.)*
2. Give the harness the minimum credentials; prefer a fine-scoped token to your personal login, and use `env:VAR` references in `notify.json` instead of plaintext secrets.
3. Keep the repository on a branch you can discard and consider setting `guard.allowed_paths` / `guard.denied_paths`; review diffs before merging (the `security-auditor` and `release-manager` profiles help, but you are the final reviewer).
4. Enable `hloop notify totp setup` (2FA step-up auth) and your chat provider's own 2FA, or use one-way alerts only.
5. After `git clone`/`pull` of a repo that has `.loop/`, run `hloop trust --show` and read the adapters, gates, guardrails, and prompts before approving.
6. Set `agent_timeout_minutes` and `max_turns_per_run` to bound a runaway agent; consider the harness's own budget flags (for example `--max-budget-usd` via an agent's `extra_args`).
7. Review `.loop/audit.jsonl` for remote commands and 2FA activity, and build or install releases made with a current Go toolchain (Go 1.24+).
