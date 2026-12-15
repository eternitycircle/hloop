# Getting Started with hloop

This tutorial walks you from a fresh install to your first verified autonomous coding loop.

## Prerequisites

- `git` installed and configured.
- At least one supported coding harness installed and signed in (for example, `agy` or `claude`).
- `hloop` installed on your `PATH` (see [INSTALL.md](INSTALL.md)).

Verify your installation:

```sh
hloop version
hloop adapter list
```

## Zero-config shortcut

If you want to try `hloop` on a repository in a single command without running `init` first:

```sh
hloop run "fix the failing tests"
```

`hloop` detects your installed harness (or uses your global default), adds a test gate if it finds `go.mod`, `package.json`, `pyproject.toml`, `pytest.ini`, or `Cargo.toml`, initializes and trusts `.loop/`, warns if you have uncommitted changes, creates a `hloop/quick-<timestamp>` branch whenever `HEAD` is not already on an `hloop/*` branch, queues the task, and starts the loop. Note that auto-detected test gates run on the host outside the agent sandbox.

For full control over setup, gates, specs, and agents, follow the guided steps below.

## 1. Try the interactive demo (optional, no AI required)

Before touching a real repository, run the built-in tour on a throwaway project:

```sh
hloop tour
```

`hloop tour` uses a built-in demo agent, costs nothing, and never modifies your real projects or global settings.

## 2. Configure your global defaults once

Choose your default harness, model tier, and any default extra agents (such as `reviewer`):

```sh
hloop setup
```

Or configure non-interactively:

```sh
hloop setup --adapter agy --tier standard --agents reviewer
hloop setup --show
```

Global defaults are saved to `~/.config/harness-loop/defaults.json` (`0600`) and inherited by every new project you initialize.

## 3. Initialize a project

In a new git repository:

```sh
mkdir hello-hloop && cd hello-hloop
git init
hloop init --yes
```

For an existing repository, use `hloop adopt` instead so an agent scans your codebase and generates `.loop/` from your existing docs and tests.

## 4. Add a verification gate

A gate is a command `hloop` runs itself before accepting a task as done. Add your test command as a gate:

```sh
hloop gate add test -- go test ./...
hloop gate list
```

Replace `go test ./...` with your project's own test command (for example `npm test` or `pytest`).

## 5. Review guardrails and trust the project

Inspect `.loop/GUARDRAILS.md` and add any project-specific rules, then approve the project configuration:

```sh
hloop trust --show
hloop trust
```

`hloop` fingerprints `config.json`, `GUARDRAILS.md`, `.loop/adapters/`, and `.loop/prompts/` outside the repository so an agent cannot silently alter them.

## 6. Define your first task with acceptance criteria

Queue a task with a verifiable Must criterion (`statement :: how verified`), or let an agent interview you and write a full spec (`hloop spec "feature" -i`):

```sh
hloop task add "Create a greeting CLI" \
  --ac "Running the CLI prints 'Hello from hloop' :: verified by unit test"
hloop spec check
hloop task list
```

## 7. Run the loop and inspect the result

Check your setup (add `--fix` to automatically add a detected test gate and enable `bwrap` or `docker` sandboxing if available), then run the loop:

```sh
hloop doctor --fix
hloop run
```

Follow live output in another terminal with `hloop logs -f` (or `hloop logs --agent` for the latest harness session). When the run finishes, inspect the ledger and completion report:

```sh
hloop status
hloop task list --all
hloop task report T1
```

## Next steps

- View live progress in a local loopback Kanban board: `hloop ui`
- Import GitHub issues or open a PR via `gh`: `hloop github import` / `hloop github pr`
- Expose project status and tasks to MCP-compatible IDEs: `hloop mcp serve`
- Run automatically on a schedule: `hloop schedule install`
- Add remote notifications and 2FA: [NOTIFICATIONS.md](NOTIFICATIONS.md)
- Enable sandbox isolation and path-scope guardrails: [CONFIGURATION.md](CONFIGURATION.md)
- Read the full 13-part reference offline: `hloop docs` (or [docs/reference/01-overview.md](reference/01-overview.md))
