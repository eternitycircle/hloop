# Troubleshooting

Start with `hloop doctor` (or `hloop doctor --fix` to add a detected test gate and enable `bwrap`/`docker` sandboxing): it checks git, the harness, the configuration, approval, gates, the definition, the schedule, and the sandbox self-test.

| Symptom | Likely cause | Fix |
|---|---|---|
| "the loop configuration ... has not been approved / changed since you last approved it" | a pull, an agent, or your editor changed `config.json`, `GUARDRAILS.md`, `prompts/` or `adapters/` | `hloop trust --show`, read it, `hloop trust` |
| a run ends `error` right away | harness not installed, not signed in, or a flag changed | `hloop doctor`, `hloop adapter test <name>`, `hloop logs --agent` |
| the same task keeps coming back | hloop rejects the finish (a gate fails, a Must criterion is not marked) | `hloop task show T5` (see the failed checks), `hloop gate run`, `hloop logs --agent` |
| "red/green proof" fails with "fail on a clean copy of HEAD" | the gate needs installed dependencies, which a clean export does not have | make the gate self-contained: `hloop gate add test --replace -- sh -c "npm ci && npm test"`, or `hloop config set tdd off` |
| the builder never marks tasks done | the harness cannot run shell commands (sandbox) or cannot find `hloop` | check the adapter's flags; set `path_extra`; the stall blocker will tell you after 3 turns |
| a blocker about `history_rewrite` | an agent amended, reset or force-pushed | inspect `git reflog`, restore if needed, then `hloop blocker resolve` |
| `rate_limited` | harness quota used up | wait, or `hloop run --force` later |
| nothing runs on schedule | not installed, paused, blocked, or in backoff | `hloop status`, `hloop schedule status`, `hloop doctor` |
| phone commands are ignored | listener not running, or a different user/chat | `hloop notify status`, `hloop notify service install`, re-pair with `hloop notify setup telegram` |
| agents ignore your edits to a prompt | the prompt changed, so the project needs approval | `hloop trust` |
| `spec check` complains about vague wording | a criterion cannot be verified as written | rewrite it as something observable, with `:: how it is verified` |
| remote command rejected as "locked" or "TOTP required" | TOTP 2FA is enabled, or 5 failed `/unlock` attempts triggered the 15-minute lockout | send `/unlock <6-digit-code>`, or wait 15 minutes after a lockout; check `hloop notify totp status` |
| notification channel silently skipped or refused | blocked by `HLOOP_ALLOWED_CHANNELS` or `hloop notify policy` | check `hloop notify policy show` and your environment variables |
| `sandbox.mode` fails to start or fails `doctor` self-test | `docker` or `bwrap` missing, image not pulled, missing `sandbox.env`, overlapping `sandbox.mounts`, or `sandbox.network none` blocks API calls | run `hloop doctor`, check `sandbox.image`/`sandbox.env`, or set `hloop config set sandbox.network bridge` |
| `hloop relay connect` refuses `http://` URL | non-loopback relay URLs require HTTPS | serve with TLS (`--tls-cert`/`--tls-key` or reverse proxy) and use `https://`, or pass `--allow-insecure-http` |
| `hloop relay serve` returns `429` for everyone behind a proxy | `X-Forwarded-For` is ignored unless the proxy is trusted | pass `--trusted-proxy <CIDR>` to `hloop relay serve` |
| `hloop github import` skips issues | author is not the repo owner or in `github.trusted_authors` | pass `--allow-author <login>` or `--all-authors`, then review with `hloop task approve <ID>` |
| `max_budget_usd` warning ("NOT enforced") or budget reached | adapter has no `cost_json_key`, or recorded spend reached the cap | use harness budget flags via `extra_args`, or inspect/reset with `hloop budget status` / `hloop budget reset` |

Logs: `.loop/runs/hloop.log` (the loop), `.loop/runs/<time>-t<turn>-<agent>.log` (each agent session), and `.loop/audit.jsonl` (remote commands, 2FA, and trust events). They are private (`0600`) and not committed. See `docs/TROUBLESHOOTING.md` for more symptoms and the FAQ.
