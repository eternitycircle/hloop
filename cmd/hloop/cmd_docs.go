package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"hloop/docs"
	"hloop/internal/store"
)

// ---------- docs: the embedded reference ----------

func cmdDocs(args []string) error {
	fs := newFS("docs")
	all := fs.Bool("all", false, "print every page")
	export := fs.String("export", "", "write the pages as markdown files into this folder")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	topics := docs.Topics()
	switch {
	case *export != "":
		if err := os.MkdirAll(*export, 0o755); err != nil {
			return err
		}
		for _, t := range topics {
			if err := store.WriteFile(filepath.Join(*export, t.File), []byte(t.Body), 0o644); err != nil {
				return err
			}
		}
		fmt.Printf("Wrote %d pages to %s (start with %s).\n", len(topics), *export, topics[0].File)
		return nil
	case *all:
		for i, t := range topics {
			if i > 0 {
				fmt.Println("\n" + strings.Repeat("=", 72) + "\n")
			}
			fmt.Print(t.Body)
		}
		return nil
	case len(pos) >= 1 && pos[0] == "find":
		word := strings.ToLower(strings.TrimSpace(strings.Join(pos[1:], " ")))
		if word == "" {
			return fmt.Errorf("usage: hloop docs find <word>")
		}
		n := 0
		for _, t := range topics {
			for _, line := range strings.Split(t.Body, "\n") {
				if strings.Contains(strings.ToLower(line), word) {
					fmt.Printf("%-16s %s\n", t.Name, strings.TrimSpace(line))
					n++
				}
			}
		}
		if n == 0 {
			fmt.Printf("Nothing found for %q. Topics: hloop docs\n", word)
		}
		return nil
	case len(pos) >= 1:
		t, ok := docs.Find(pos[0])
		if !ok {
			return fmt.Errorf("no reference page %q; run `hloop docs` for the list", pos[0])
		}
		fmt.Print(t.Body)
		return nil
	}
	fmt.Println("hloop reference (also in docs/reference/ in the source). Read one with `hloop docs <topic>`.")
	fmt.Println()
	for _, t := range topics {
		fmt.Printf("  %-16s %s\n", t.Name, t.Title)
	}
	fmt.Println()
	fmt.Println("  hloop docs find <word>     search all pages")
	fmt.Println("  hloop docs --all           everything, in reading order")
	fmt.Println("  hloop docs --export DIR    save the pages as files to read in an editor or browser")
	fmt.Println("  hloop tour                 interactive walkthrough on a demo project")
	return nil
}

// helpTopics maps commands to the reference page that explains them.
var helpTopics = map[string]string{
	"setup": "getting-started", "init": "getting-started", "adopt": "getting-started", "doctor": "troubleshooting", "trust": "safety",
	"spec": "defining-work", "plan": "defining-work", "task": "defining-work", "decision": "defining-work",
	"idea": "defining-work", "lesson": "defining-work", "blocker": "running", "note": "running",
	"run": "running", "status": "running", "pause": "running", "resume": "running", "logs": "running",
	"schedule": "running", "projects": "running", "gate": "verification", "review": "verification",
	"agent": "agents", "adapter": "agents", "skill": "agents", "notify": "phone", "relay": "phone", "config": "commands",
	"github": "defining-work", "ui": "running", "mcp": "agents",
	"tour": "overview", "docs": "overview", "files": "files", "release": "releases",
}

// cmdHelpSummary provides concise, up-to-date subcommand and flag help right in the terminal.
var cmdHelpSummary = map[string]string{
	"setup": `hloop setup - configure default harness, model tier, and agents

Usage:
  hloop setup                                  interactive global setup (~/.config/harness-loop/defaults.json)
  hloop setup --show                           show current global defaults
  hloop setup --project [--show]               configure or show the current project's .loop/config.json

Flags:
  --adapter <name>     default harness adapter (e.g. agy, claude-code, codex)
  --tier <tier>        default model tier (fast, standard, critical, or none)
  --agents <list>      comma-separated extra agents (e.g. reviewer, or none)
  --sandbox <mode>     default sandbox mode (docker, bwrap, or none)
  --skip-permissions   allow harness --dangerously-skip-permissions
  --project            apply to the current project instead of global defaults
  --show               show current configuration without modifying anything
  -C <dir|name>        target project (used with --project)
`,
	"notify": `hloop notify - configure notifications, 2FA, corporate policy, and RBAC

Usage:
  hloop notify setup slack [--url <url|env:VAR>] [--bot --token <tok> --owner <U...>]
  hloop notify setup discord [--url <url|env:VAR>] [--bot --token <tok> --owner <id>]
  hloop notify setup teams [--url <url|env:VAR>] [--sso --client-id <id> --tenant <id>]
  hloop notify setup webhook [--url <url|env:VAR>] [--secret <sec|env:VAR>]
  hloop notify setup telegram [--token <bot-token>]
  hloop notify setup ntfy [--topic <topic>] [--server <url>]
  hloop notify mode <slack|discord|teams> <1-way|2-way>    switch between 1-way alerts and 2-way control
  hloop notify test                                        send a test notification
  hloop notify status                                      show all channels, 2FA, policy, and service state
  hloop notify off [slack|discord|teams|webhook|telegram|ntfy|desktop|all]
  hloop notify totp setup [--window 15] | disable | status 2FA step-up auth (/unlock <code>)
  hloop notify policy allow <ch1,ch2> | disable <ch1,ch2> | clear | show
  hloop notify role set <ch> <user-id> viewer|approver|admin | list | remove <ch> <user-id>
  hloop notify listen                                      run all configured 2-way listeners (Telegram, Slack, Discord)
  hloop notify service install | remove                    install/remove background listener service
`,
	"relay": `hloop relay - self-hosted multi-user relay for one shared workspace bot

Usage:
  hloop relay serve [--listen 127.0.0.1:8787] [--token env:HLOOP_RELAY_TOKEN] [--users-file users.json] [--tls-cert cert.pem --tls-key key.pem] [--trusted-proxy cidr,...]
  hloop relay connect --url <https://...> --token <tok|env:VAR> --user <slack:U...> [--allow-insecure-http] [--save=true]
  hloop relay status

See docs/SELF_HOSTED_RELAY.md for 2-3 developer and enterprise setup guides.
`,
	"config": `hloop config - inspect or update .loop/config.json settings

Usage:
  hloop config show
  hloop config set <key> <value>

Common keys:
  tdd                          on | off
  max_turns_per_run            integer (default 25)
  max_budget_usd               float USD spend cap (0 disables)
  sandbox.mode                 none | docker | bwrap
  sandbox.image                container image for docker mode
  sandbox.network              none | bridge
  sandbox.skip_permissions     true | false (allow --dangerously-skip-permissions)
  sandbox.env                  comma-separated env var names to pass into sandbox
  sandbox.mounts               comma-separated /abs/path:ro|rw extra mounts
  guard.allowed_paths          comma-separated repo path prefixes/globs
  guard.denied_paths           comma-separated repo path prefixes/globs
  guard.path_scope             block | notify | off
  github.trusted_authors       comma-separated GitHub logins trusted by hloop github import
  guard.protected_branches     comma-separated branch names
  guard.history_rewrite        block | notify | off
  remote_tasks                 approve | auto
`,
	"github": `hloop github - import GitHub issues or create pull requests via gh

Usage:
  hloop github import [--label <label>] [--limit 10] [-C <dir|name>]
  hloop github pr [--draft] [--base main] [-C <dir|name>]

Imported issues respect remote_tasks (held as proposed unless remote_tasks=auto).
`,
	"ui": `hloop ui - lightweight local loopback-only Kanban web dashboard

Usage:
  hloop ui [--listen 127.0.0.1:8788] [-C <dir|name>]

Binds strictly to loopback addresses with DNS-rebinding protection and CSP headers.
`,
	"mcp": `hloop mcp - read-only stdio MCP server (JSON-RPC 2.0)

Usage:
  hloop mcp serve [-C <dir|name>]

Exposes hloop_status and hloop_tasks tools to MCP-compatible IDEs and agents.
`,
}

func cmdHelp(args []string) error {
	if len(args) == 0 {
		usage(os.Stdout)
		fmt.Println("Tip: run `hloop help <command>` (e.g. `hloop help notify`, `hloop help setup`, `hloop help relay`, `hloop help config`) for subcommands and flags.")
		return nil
	}
	if brief, ok := cmdHelpSummary[args[0]]; ok {
		fmt.Print(brief)
		return nil
	}
	topic := args[0]
	if t, ok := helpTopics[topic]; ok {
		topic = t
	}
	t, ok := docs.Find(topic)
	if !ok {
		usage(os.Stdout)
		return fmt.Errorf("no help for %q", args[0])
	}
	if args[0] != t.Name {
		fmt.Printf("(`hloop %s --help` lists the flags; this is the reference page that covers it)\n\n", args[0])
	}
	fmt.Print(t.Body)
	return nil
}

// ---------- AGENTS.md / CLAUDE.md pointer ----------

const agentsBlockStart = "<!-- hloop:start (managed by `hloop skill install --agents-md`; edit outside these markers) -->"
const agentsBlockEnd = "<!-- hloop:end -->"

const agentsBlockBody = `## Autonomous loop (hloop)

This repository is worked on by an hloop loop. Its state lives in ` + "`.loop/`" + ` and changes only through the ` + "`hloop`" + ` command.

- What the product is: ` + "`.loop/PRD.md`" + `. Feature specs: ` + "`.loop/specs/<feature>/spec.md`" + `.
- Rules every agent follows: ` + "`.loop/GUARDRAILS.md`" + `. Current state: ` + "`.loop/CURRENT.md`" + `. Progress: ` + "`.loop/PROGRESS.md`" + ` (full history in ` + "`.loop/PROGRESS_LOG.md`" + `).
- Never edit ` + "`.loop/ledger.json`" + ` or the generated views (PROGRESS, PROGRESS_LOG, DECISIONS, LESSONS, reports, specs/*/tasks.md).
- To add or inspect work: ` + "`hloop status`" + `, ` + "`hloop task add \"...\" --ac \"statement :: how verified\"`" + `, ` + "`hloop docs`" + `.`

// upsertManagedBlock adds or replaces hloop's block in a markdown file,
// leaving everything outside the markers untouched.
func upsertManagedBlock(path, body string) (string, error) {
	block := agentsBlockStart + "\n" + body + "\n" + agentsBlockEnd + "\n"
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	s := string(old)
	i, j := strings.Index(s, agentsBlockStart), strings.Index(s, agentsBlockEnd)
	var out, verb string
	switch {
	case i >= 0 && j > i:
		out = s[:i] + block + strings.TrimPrefix(s[j+len(agentsBlockEnd):], "\n")
		verb = "updated"
	case len(strings.TrimSpace(s)) == 0:
		out, verb = block, "created"
	default:
		out, verb = strings.TrimRight(s, "\n")+"\n\n"+block, "added a section to"
	}
	if out == s {
		return "unchanged", nil
	}
	return verb, store.WriteFile(path, []byte(out), 0o644)
}
