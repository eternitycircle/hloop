# Developer Guide

This guide is for maintainers and contributors building, testing, modifying, and releasing `hloop`.

## Architecture overview

`hloop` is a single static Go binary with **zero third-party Go dependencies** (standard library only, enforced by `go.mod` and `.loop/GUARDRAILS.md`).

A human configures a project once in `.loop/`. `hloop run` then drives coding-agent CLIs ("harnesses") turn by turn, verifies their work with gates and detectors, and persists all state in `.loop/ledger.json`. Inside an agent run (`$HLOOP_AGENT` set), agents interact with `hloop` only through an allow-listed subset of CLI subcommands.

```
cmd/hloop (CLI + agent allow-list)
   ├── internal/engine    (turn loop, guards, git/path detectors, gates, TDD verify, reports, releases)
   ├── internal/adapter   (argv-only harness definitions, sandbox wrapper, process-group timeout, output classifier)
   ├── internal/store     (Project, Config, Ledger + file locking, trust fingerprint, view rendering, audit JSONL)
   ├── internal/notify    (Slack/Discord/Teams/Telegram/ntfy/webhook dispatch, 2-way listeners, RBAC, TOTP 2FA, relay)
   ├── internal/scaffold  (init/upgrade templates, repo discovery for adopt, agent profiles, spec check)
   ├── internal/sched     (cron / launchd / Windows Task Scheduler entry generation)
   └── docs               (go:embed reference/*.md for `hloop docs`)
```

### How a turn flows (`internal/engine/engine.go`)

1. **Pre-turn**: Drain `.loop/inbox.jsonl` into steering notes; under the ledger file lock, stop if any blocker is open, otherwise promote the next pending task and record `StartCommit`.
2. **Prompt construction**: Combine the role prompt from `.loop/prompts/` (or built-in default) with the generated run context (current task, spec path, acceptance criteria, gates, TDD instructions, steering notes, approved lessons).
3. **Trust and adapter run**: Verify the project trust fingerprint (`RequireTrust`), snapshot the working tree (for `loop-only` and `docs` modes) or record git HEAD (for `write` mode), strip `HLOOP_*` secret env vars, optionally wrap the command in `docker` or `bwrap`, and execute the harness without a shell.
4. **Classification**: Classify the exit code and output tail as `ok`, `rate_limited`, `timeout`, `error`, or `missing`.
5. **Scope guards and detectors**: Revert out-of-scope writes for `loop-only` (`.loop/`) and `docs` (`docs/`, root `*.md`, `.loop/`) agents. For `write` agents, run post-turn detectors (`history_rewrite`, `protected_commit`, `dependency_change`, `mass_delete`, and `path_scope`).
6. **Verification**: Re-check finished tasks: all Must criteria marked `pass` with evidence, all applicable gates passing (worktree or clean `git archive` export), and red/green TDD proof if `tdd` is `on`. Failures reopen the task and queue feedback for the next turn; passes write `.loop/reports/<ID>.md`.
7. **Persistence and secondary agents**: Render generated views (`PROGRESS.md`, `DECISIONS.md`, `LESSONS.md`, `PROGRESS_LOG.md`), commit `.loop/` if `commit_ledger` is enabled, check stall thresholds, and run due secondary agents (such as `reviewer`).

For deeper architectural detail and risk analysis, see `.loop/ARCHITECTURE.md`.

## Repository layout

| Path | Purpose |
|---|---|
| `cmd/hloop/` | CLI entry point (`main.go`), subcommand handlers (`cmd_*.go`, including `cmd_github.go`, `cmd_ui.go`, `cmd_mcp.go`), and end-to-end tests (`*e2e*_test.go`) |
| `internal/store/` | Ledger, config, user defaults, file locking (`O_EXCL` with Windows delete-pending retry), atomic writes, `v2:` trust fingerprinting, hardened `GitCommand` (`git.go`), structured budget helpers (`budget.go`), view rendering, audit logging |
| `internal/adapter/` | Built-in and custom harness adapters (`cost_json_key`), hardened `docker`/`bwrap` sandbox wrapping with read-only `.git` overlays (`sandbox.go`), OS-specific process-group handling |
| `internal/engine/` | Loop engine, scope guards, git and path-scope detectors, isolated git worktree helpers (`worktree.go`), gate/TDD verification with scrubbed env, completion reports, release automation |
| `internal/notify/` | Notification dispatchers (Slack, Discord, Teams, Telegram, ntfy, signed webhook, desktop), two-way listeners, RBAC, RFC 6238 TOTP (with replay protection), self-hosted relay (`--trusted-proxy`) |
| `internal/scaffold/` | Project initialization, zero-config test-gate detection (`zeroconfig.go`), upgrade, repo discovery (`adopt`), built-in agent profiles, deterministic `spec check` |
| `internal/sched/` | OS scheduler generation (cron, launchd, Windows Task Scheduler) |
| `docs/` | User and developer documentation, `docs/embed.go` embedding `docs/reference/*.md`, and `docs/ci_pinning_test.go` |
| `scripts/` | `build-all.sh`, `install.sh`, `install.ps1`, `set-repo.sh` |
| `.github/` | `workflows/ci.yml` (Ubuntu, macOS, Windows; `govulncheck@v1.11.0`; `min-go` 1.24 build), `workflows/codeql.yml`, `workflows/release.yml` (with SLSA provenance attestation), and `dependabot.yml` |

## Setting up a development environment

Requirements:
- **Go 1.24+** (`go.mod` targets Go 1.24; CI tests with `go-version: stable` and verifies minimum Go `1.24` compatibility).
- **Git** (used by end-to-end tests).
- No external Go dependencies or package managers are required.

Clone the repository and verify your toolchain:

```sh
git clone https://github.com/eternitycircle/hloop.git
cd hloop
go version
```

## Building

Build a local binary:

```sh
go build -o hloop ./cmd/hloop
```

Build all six release archives (`linux`, `darwin`, `windows` on `amd64` and `arm64`) plus `checksums.txt` into `dist/`:

```sh
scripts/build-all.sh 0.8.2
```

## Running tests and verification gates

The project's CI and `hloop` verification gates are:

```sh
go vet ./...
go test ./...
```

On Linux and macOS, CI also runs the race detector:

```sh
go test -race ./...
```

Notes on the test suite:
- All 171 top-level tests across 8 packages run offline without calling any real LLM or external network service.
- End-to-end tests in `cmd/hloop/` compile the binary once in `TestMain` and drive a POSIX shell fake harness (`e2e_test.go`). End-to-end tests are skipped on Windows.
- If you run `go test ./...` from inside an `hloop` agent session (where `HLOOP_AGENT` and `HLOOP_PROJECT` are exported), clear those variables first so subprocess tests behave like a human shell:
  ```sh
  env -u HLOOP_AGENT -u HLOOP_PROJECT -u HLOOP_ROLE -u HLOOP_BIN go test ./...
  ```
- Optional static security scanners (install outside the repository so `go.mod` stays stdlib-only):
  ```sh
  govulncheck ./...
  gosec ./...
  ```

## Coding conventions and project boundaries

- **Zero third-party Go dependencies**: Never add `require` entries to `go.mod`. Everything—including TOTP, QR rendering, HTTP clients/servers, and archive handling—uses the Go standard library.
- **Backward compatibility for `.loop/`**: Ledgers and configs from `0.3.0` onward must continue to load unchanged, and the trust fingerprint hash formula in `internal/store/trust.go` must remain compatible. Adding optional fields is safe; renaming or removing existing fields is not.
- **Security invariants**:
  - Never invoke harnesses through a shell; adapters are argv arrays only.
  - Route all non-test `git` invocations through `store.GitCommand` / `engine.GitCommand` (enforced by `TestNoDirectGitExecOutsideHelper`).
  - Pin all GitHub Actions in `.github/workflows/*.yml` to full 40-character commit SHAs (enforced by `TestWorkflowActionsPinnedToFullSHA`).
  - Validate user-supplied names and paths (`ValidName`, `ValidPromptPath`, `SafeName`).
  - Keep sensitive files (`notify.json`, `defaults.json`, run logs, `audit.jsonl`) at `0600` and directories at `0700`/`0750`.
  - Scrub tokens and webhook URLs from errors, and strip `HLOOP_*` secret env vars from agent subprocesses and verification gates.
  - Run a security audit after each code change (project lesson L3).
- **Embedded reference docs**: Every file in `docs/reference/*.md` must begin with a `# Title` heading followed by a non-empty summary paragraph (verified by `docs/embed_test.go`).
- **Branching**: Work on feature branches; do not commit directly to `main`.

## How to release

1. Ensure all release tasks are finished, no blockers are open, and `go vet ./... && go test ./...` pass on a clean working tree.
2. Preview the release checks and brief:
   ```sh
   hloop release 0.8.2 --dry-run
   ```
3. Run the release workflow to generate/update `docs/releases/v<version>.md`, `CHANGELOG.md`, and documentation, commit them, and create a local annotated tag:
   ```sh
   hloop release 0.8.2 --tag
   ```
   `hloop release` never pushes commits or tags.
4. Review the generated commit and tag, then push the branch/PR and tag to GitHub when ready (see [PUBLISHING.md](PUBLISHING.md)). Pushing a `v*` tag triggers `.github/workflows/release.yml`, which runs `go vet ./...` and `go test -race ./...`, builds all six platform archives via `scripts/build-all.sh`, generates build provenance attestations (`actions/attest-build-provenance`), and publishes the GitHub Release with `checksums.txt`.
