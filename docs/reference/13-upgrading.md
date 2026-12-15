# Upgrading

Install the new binary, then in each project:

```sh
hloop init --upgrade                    # adds what is missing, never overwrites
hloop init --upgrade --refresh-prompts  # also replaces the built-in role prompts (old ones kept as .bak)
hloop doctor
```

Use `--refresh-prompts` unless you edited `prompts/builder.md`, `reviewer.md`, `planner.md`, `spec-writer.md` or `interviewer.md` yourself; then compare by hand. The prompts are what teach agents about new features.

## From 0.8.0 to 0.8.2

Nothing to migrate; existing `.loop/` projects load unchanged. New: `max_budget_usd` and `hloop budget status|reset` (structured JSON `cost_json_key` only), `hloop relay serve --trusted-proxy <CIDR>`, `hloop github import --allow-author` / `--all-authors` and `github.trusted_authors`, SLSA release build provenance (`gh attestation verify`), read-only `.git` sandbox protection + hardened host `git` calls, scrubbed verification gate environments, and a Windows file-lock retry fix. Note that `hloop github import` now always creates imported issues as `proposed` (regardless of `remote_tasks`) and filters to repository owners or trusted authors by default, and zero-config `hloop run "<prompt>"` now branches off any non-`hloop/*` branch.

## From 0.7.0 to 0.8.0

Nothing to migrate; existing `.loop/` projects load unchanged and legacy `trust.json` entries upgrade transparently to canonical `v2:` fingerprints on first check. New: zero-config `hloop run "<prompt>"`, `hloop doctor --fix`, `hloop ui`, `hloop github import|pr`, `hloop mcp serve`, `sandbox.env`/`sandbox.mounts` and `doctor` sandbox self-test, native relay TLS (`--tls-cert`/`--tls-key`), and TOTP `/note` gating + replay protection. Note that `hloop relay serve` now defaults to `127.0.0.1:8787` and `hloop relay connect` requires `https://` for non-loopback URLs unless `--allow-insecure-http` is passed.

## From 0.6.x to 0.7.0

Nothing to migrate; existing `.loop/` projects load unchanged. New: `hloop setup` for global/per-project defaults, Slack/Discord/Teams two-way bots and signed webhooks, `hloop notify totp`, `hloop notify policy`, `hloop notify role`, `hloop relay`, `sandbox.*` wrapping, `guard.allowed_paths`/`denied_paths`, and `.loop/audit.jsonl`.

## From 0.5.x to 0.6.0

Nothing to migrate. New: `hloop release` (see `hloop docs releases`). `init --upgrade --refresh-prompts` also refreshes the technical writer's prompt once it exists.

## From 0.4.x to 0.5.0

- `PROJECT_SCOPE.md` is renamed to `PRD.md` (the content is unchanged; the new PRD template adds goals and non-goals, non-functional requirements and success metrics; add them with `hloop spec --project`). Until you upgrade, hloop keeps reading `PROJECT_SCOPE.md`.
- New: `PROGRESS_LOG.md`, the complete history (it is generated, so it covers everything already in the ledger).
- Feature specs now live in folders: `specs/<feature>/spec.md`, with a generated `tasks.md`. Specs written by 0.4.0 as `specs/<feature>.md` keep working.

## From 0.3.x

Everything above, plus `GUARDRAILS.md`, `CURRENT.md`, `specs/`, `reports/`, the spec-writer prompt and the `check` notification. Then add a gate (`hloop gate add test -- ...`) and see which tasks need criteria (`hloop spec check`). A project approved by 0.3.0 stays approved.

## From antigravity-harness / harness-runner

Run `hloop adopt` in each project and remove the old cron entry for `run_antigravity.sh`; `hloop schedule install` replaces it. See `docs/MIGRATING.md`.
