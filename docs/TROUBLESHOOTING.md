# Troubleshooting and FAQ

Start every diagnosis with `hloop doctor`. It checks git, your harness binary, configuration, trust approval, gates, project definition, and schedule.

## Common problems

### "the loop configuration ... has not been approved / changed since you last approved it"
- **Cause**: A `git pull`, an agent, or a manual edit changed `.loop/config.json`, `.loop/GUARDRAILS.md`, `.loop/prompts/`, or `.loop/adapters/`.
- **Fix**: Inspect the changes and re-approve them:
  ```sh
  hloop trust --show
  hloop trust
  ```

### A run ends with `error` immediately
- **Cause**: The harness binary is not on `PATH`, is not signed in, or a vendor flag changed in a newer CLI version.
- **Fix**: Run `hloop doctor`, inspect the last harness output with `hloop logs --agent`, and test the adapter in a throwaway directory:
  ```sh
  hloop adapter test <name>
  ```

### The same task keeps coming back to the builder
- **Cause**: `hloop` rejected the finish because a Must acceptance criterion was not marked `pass` with evidence, a gate failed, or red/green TDD verification failed.
- **Fix**: Check the recorded rejection reason and rerun the gates yourself:
  ```sh
  hloop task show <ID>
  hloop gate run
  hloop logs --agent
  ```

### Red/green TDD proof fails on a clean copy of `HEAD`
- **Cause**: With `tdd on` (or `--where export`), `hloop` runs gates on a clean `git archive` export that does not include untracked directories such as `node_modules/` or `.venv/`.
- **Fix**: Make the gate self-contained (for example `hloop gate add test --replace -- sh -c "npm ci && npm test"`), or disable TDD mode with `hloop config set tdd off`.

### The builder never marks tasks done and hits a stall blocker
- **Cause**: The harness cannot run shell commands (for example because of a restrictive sandbox) or cannot locate `hloop` on `PATH`. After `max_stalled_turns` (default `3`), `hloop` stops and opens a blocker.
- **Fix**: Run `hloop adapter test <name>` to verify shell execution, set `hloop config set path_extra <dir>` if `hloop` is not on the harness's `PATH`, or adjust the limit with `hloop config set max_stalled_turns 5`.

### A blocker fires for `history_rewrite` or `path_scope`
- **Cause**: A write-mode agent amended/reset/force-pushed git history, or edited files outside `guard.allowed_paths` / inside `guard.denied_paths`.
- **Fix**: Inspect `git status`, `git diff`, and `git reflog`, restore anything unintended, then resolve the blocker:
  ```sh
  hloop blocker resolve <ID> --answer "Reviewed and cleaned up"
  ```

### A run stops with `rate_limited`
- **Cause**: The harness exited non-zero and its output matched a rate-limit or quota pattern. `hloop` records a backoff (`rate_limit_backoff_minutes`, default `300`) before retrying.
- **Fix**: Wait for the backoff to expire, or override it once your quota resets with:
  ```sh
  hloop run --force
  ```

### Nothing runs on schedule
- **Cause**: The schedule is not installed, the project is paused, a blocker is open, or the loop is in rate-limit backoff.
- **Fix**: Check state and resume if needed:
  ```sh
  hloop status
  hloop schedule status
  hloop resume
  ```

### Remote chat commands are ignored or denied
- **Cause**: The listener is not running, the channel is set to `1-way` mode, the sender's immutable User ID is not the owner or granted an RBAC role, or the Telegram chat was not paired.
- **Fix**: Check channel status, mode, and roles:
  ```sh
  hloop notify status
  hloop notify role list
  hloop notify service install
  ```
  For Slack, Discord, or Teams, make sure two-way mode is enabled (`hloop notify mode <channel> 2-way`).

### Remote command rejected with "TOTP required" or locked out
- **Cause**: TOTP 2FA is enabled (`totp.enabled: true`). High-impact commands require `/unlock <6-digit-code>` first. Five consecutive failed `/unlock` attempts lock `/unlock` for 15 minutes.
- **Fix**: Send `/unlock <6-digit-code>` in chat. If locked out, wait 15 minutes and verify your authenticator clock is synced. Check status locally with `hloop notify totp status`.

### A notification channel is skipped or refused
- **Cause**: Blocked by the `HLOOP_ALLOWED_CHANNELS` environment variable (highest priority) or `hloop notify policy`.
- **Fix**: Inspect the active policy and environment:
  ```sh
  hloop notify policy show
  env | grep HLOOP_ALLOWED_CHANNELS
  ```

### Sandbox mode fails to start the harness
- **Cause**: `docker` or `bwrap` is not installed, `sandbox.image` is missing or not pulled, or `sandbox.network none` blocks the harness from reaching its LLM API.
- **Fix**: Verify `docker` or `bwrap` works on the host, pull the configured image, or switch network mode to `bridge`:
  ```sh
  hloop config set sandbox.network bridge
  ```

### Where to find logs
- Loop log: `.loop/runs/hloop.log`
- Per-session agent logs: `.loop/runs/<timestamp>-t<turn>-<agent>.log`
- Security and remote-control audit log: `.loop/audit.jsonl` (or `~/.config/harness-loop/audit.jsonl`)

All logs are written with `0600` permissions and are not committed to git.

---

## Frequently Asked Questions (FAQ)

### Can I edit `.loop/PROGRESS.md`, `DECISIONS.md`, or `LESSONS.md` by hand?
No. Those files (along with `PROGRESS_LOG.md`) are generated from `.loop/ledger.json`. Always use `hloop task`, `hloop decision`, `hloop lesson`, `hloop idea`, and `hloop blocker` so concurrent updates are locked and views stay in sync.

### Why does `hloop` refuse to run after I edit `.loop/prompts/builder.md`?
Prompts, `config.json`, `GUARDRAILS.md`, and `.loop/adapters/` are included in the trust fingerprint so an agent cannot modify its own instructions. After intentional edits, run `hloop trust`.

### Does `hloop` require an internet connection to read documentation?
No. All 13 reference pages in `docs/reference/` are embedded into the `hloop` binary. Run `hloop docs`, `hloop docs <topic>`, or `hloop docs find <word>` offline.

### How do I avoid storing bot tokens or webhook URLs in plaintext?
Set any secret field in `~/.config/harness-loop/notify.json` to `env:VAR_NAME` (for example `"webhook_url": "env:HLOOP_SLACK_WEBHOOK"`). `hloop` resolves the environment variable at runtime and strips `HLOOP_*` notification and 2FA secret variables before launching agent subprocesses.

### How can multiple developers share one Slack, Discord, or Teams bot?
Run `hloop relay serve` on a shared VM or container behind TLS, optionally with `--users-file users.json` for per-user Bearer token isolation, and have each developer connect outbound with `hloop relay connect`. See [SELF_HOSTED_RELAY.md](SELF_HOSTED_RELAY.md).

### How do I use a coding harness that is not built in?
Run `hloop adapter learn <tool>` (or `hloop adapter add`), then verify it with `hloop adapter test <tool>`. See [ADAPTERS.md](ADAPTERS.md).
