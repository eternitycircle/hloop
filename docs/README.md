# Documentation Index

## Users

- [README](../README.md) — Project overview, quick install, and verification status.
- [Installing](INSTALL.md) — System requirements, one-line installers, offline archives, building from source, upgrading, and uninstalling.
- [Getting Started](GETTING_STARTED.md) — Step-by-step tutorial from a fresh install to your first verified loop.
- [Configuration & Setup](CONFIGURATION.md) — Global and per-project `hloop setup`, `hloop config`, `docker`/`bwrap` sandboxing, path-scope guardrails, and audit logging.
- [Harness Adapters](ADAPTERS.md) — Built-in harnesses, verification status, model tiers, custom adapters, and wrapper scripts.
- [Notifications & Remote Control](NOTIFICATIONS.md) — Slack, Discord, Microsoft Teams, Telegram, ntfy, signed webhooks, RBAC, corporate channel policy, and TOTP 2FA.
- [Self-Hosted Multi-User Relay](SELF_HOSTED_RELAY.md) — Share one workspace bot across multiple developers' laptops with `hloop relay`.
- [Troubleshooting & FAQ](TROUBLESHOOTING.md) — Common symptoms, causes, fixes, log locations, and frequently asked questions.
- [Migrating](MIGRATING.md) — Upgrading from `antigravity-harness`, `harness-runner`, and earlier `hloop` versions.
- [Security Model](../SECURITY.md) — Threat model, trust fingerprinting, protections, limitations, and hardening checklist.

### Built-in Reference (`hloop docs`)

These 13 pages are embedded in the binary for offline use via `hloop docs [topic]`:

- [01 Overview](reference/01-overview.md) — Core concepts, lifecycle, and glossary.
- [02 Getting Started](reference/02-getting-started.md) — Quick setup path from install to scheduled runs.
- [03 Files](reference/03-files.md) — What lives in `.loop/` and `$HLOOP_HOME`.
- [04 Defining Work](reference/04-defining-work.md) — PRDs, feature specs, tasks, criteria, ideas, lessons, and decisions.
- [05 Running](reference/05-running.md) — Running the loop, rate limits, scheduling, and logs.
- [06 Verification](reference/06-verification.md) — Acceptance criteria, gates, red/green TDD proof, and completion reports.
- [07 Agents](reference/07-agents.md) — Built-in profiles, custom agents, roles, modes, triggers, and model tiers.
- [08 Notifications & Remote Control](reference/08-phone.md) — Chat commands, two-way setup, RBAC, relay, 2FA, and events.
- [09 Command Reference](reference/09-commands.md) — Every CLI command, flag, and configuration key with defaults.
- [10 Safety](reference/10-safety.md) — Short summary of the security model and checklist.
- [11 Troubleshooting](reference/11-troubleshooting.md) — Quick symptom/fix table.
- [12 Releases](reference/12-releases.md) — Automated release checks, briefs, and technical writer workflow.
- [13 Upgrading](reference/13-upgrading.md) — Per-version upgrade notes.

## Developers

- [Developer Guide](DEVELOPER.md) — Architecture overview, repository layout, development setup, building, testing, conventions, and releasing.
- [Publishing](PUBLISHING.md) — Pushing review branches, tagging pre-releases, and GitHub Actions release workflow.

## Releases

- [Changelog](../CHANGELOG.md) — Complete version history in Keep a Changelog format.
- [v0.8.2 Release Notes](releases/v0.8.2.md) — Sandbox `.git` protection, scrubbed gate env, GitHub import hardening, structured budget tracking (`hloop budget`), relay `--trusted-proxy`, build provenance, and Windows lock-file fix (2026-12-15).
- [v0.8.0 Release Notes](releases/v0.8.0.md) — Zero-config `hloop run`, `doctor --fix`, `hloop ui`, `hloop github`, `hloop mcp serve`, and security hardening (2026-12-14).
- [v0.7.0 Release Notes](releases/v0.7.0.md) — First formal release (2026-12-14).
