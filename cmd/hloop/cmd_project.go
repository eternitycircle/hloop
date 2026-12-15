package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"hloop/internal/adapter"
	"hloop/internal/engine"
	"hloop/internal/notify"
	"hloop/internal/scaffold"
	"hloop/internal/sched"
	"hloop/internal/store"
)

func agentEnv(p store.Project, role string) []string {
	return []string{"HLOOP_BIN=" + exePath(), "HLOOP_PROJECT=" + p.Root, "HLOOP_AGENT=" + role, "HLOOP_ROLE=" + role}
}

func warnPermissions(ad adapter.Adapter) {
	if ad.SkipsPermissions {
		fmt.Printf("Note: %s runs unattended with approval prompts disabled. It can run any command as you.\n"+
			"      Use a dedicated machine, VM, container or user, and keep powerful credentials out of reach.\n", ad.Name)
	}
}

// ---------- init ----------

func cmdInit(args []string) error {
	fs := newFS("init")
	adapterName := fs.String("adapter", "", "harness adapter (agy, claude-code, or your own)")
	name := fs.String("name", "", "project name")
	ai := fs.Bool("ai", false, "let your harness interview you interactively")
	yes := fs.Bool("yes", false, "accept detected defaults without asking questions")
	verify := fs.Bool("verify", false, "check that the project documents are complete")
	force := fs.Bool("force", false, "re-create the documents of an existing project")
	upgrade := fs.Bool("upgrade", false, "add what a project made by an older hloop is missing (never overwrites)")
	refresh := fs.Bool("refresh-prompts", false, "with --upgrade: replace the built-in role prompts with this version's (old ones kept as .bak)")
	var from strList
	fs.Var(&from, "from", "with --ai: a source document or folder for the interviewer to read first (repeatable)")
	dir := fs.String("C", "", "project directory")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}

	if *upgrade {
		p, err := resolveProject(*dir)
		if err != nil {
			return err
		}
		if !p.IsTrusted() {
			return p.RequireTrust()
		}
		keep := p.PreserveTrust()
		did, err := scaffold.Upgrade(p, *refresh)
		keep()
		for _, d := range did {
			fmt.Println("-", d)
		}
		if err != nil {
			return err
		}
		if len(did) == 0 {
			fmt.Println("Already up to date.")
		} else {
			fmt.Println("Done. Review .loop/GUARDRAILS.md (the rules every agent follows) and fill in its project-specific section; after you edit it, approve it with `hloop trust`.")
		}
		offerGate(p, false)
		return nil
	}

	if *verify {
		p, err := resolveProject(*dir)
		if err != nil {
			return err
		}
		cfg, err := p.LoadConfig()
		if err != nil {
			return err
		}
		problems := append(cfg.Validate(), scaffold.Verify(p)...)
		findings := scaffold.SpecCheck(p, cfg, "")
		for _, f := range findings {
			if f.Level == "error" {
				problems = append(problems, fmt.Sprintf("%s: %s", f.Where, f.Text))
			}
		}
		if len(problems) == 0 {
			fmt.Println("Project documents look complete.")
			if n := len(findings); n > 0 {
				fmt.Printf("(%d spec-check warning(s): see `hloop spec check`)\n", n)
			}
			return nil
		}
		for _, x := range problems {
			fmt.Println("-", x)
		}
		return errSilent
	}

	root := "."
	if *dir != "" {
		root = *dir
	}
	if len(pos) > 0 {
		root = pos[0]
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a directory", abs)
	}

	d := scaffold.Discover(abs)
	def := d.Prefill(*name)
	ans := def
	switch {
	case *yes || *ai || !isTTY():
	default:
		if len(d.Commits) >= 5 || len(d.Docs) >= 2 {
			fmt.Println("This looks like a project that is already under way. `hloop adopt` can read it and fill in these files for you.")
			fmt.Println("Continuing with the questionnaire; press Ctrl+C to switch.")
			fmt.Println()
		}
		ans = scaffold.Ask(os.Stdin, os.Stdout, def)
	}

	ad := *adapterName
	if ad == "" {
		if ud, err := store.LoadUserDefaults(); err == nil && ud.Adapter != "" {
			ad = ud.Adapter
		} else {
			ad = scaffold.DetectAdapter()
		}
	}
	if _, err := adapter.Load(ad, ""); err != nil {
		return err
	}
	if prev := (store.Project{Root: abs}); prev.Exists() && !prev.IsTrusted() {
		return store.ErrUntrusted{Root: abs, Changed: prev.HasTrustRecord()}
	}
	p, err := scaffold.Create(scaffold.Options{Root: abs, Adapter: ad, Answers: ans, Force: *force})
	if err != nil {
		return err
	}
	reg, err := store.Register(ans.Name, abs)
	if err != nil {
		return err
	}
	if err := p.Trust(); err != nil {
		return err
	}
	fmt.Printf("Created %s (registered as %q, harness: %s)\n", p.Dir(), reg, ad)

	if *ai {
		a, _ := adapter.Load(ad, p.Dir())
		warnPermissions(a)
		cfg, err := p.LoadConfig()
		if err != nil {
			return err
		}
		sources, err := sourcesBlock(from)
		if err != nil {
			return err
		}
		if err := defineProject(p, cfg, true, sources, "", ""); err != nil {
			fmt.Println(err)
			fmt.Printf("Paste the contents of %s into your harness instead, then run: hloop init --verify\n", p.Path("prompts", "interviewer.md"))
			return nil
		}
	}
	offerGate(p, *yes)

	problems := scaffold.Verify(p)
	if len(problems) > 0 {
		fmt.Println("\nStill to do:")
		for _, x := range problems {
			fmt.Println(" -", x)
		}
		fmt.Println("\nTip: `hloop plan \"<what you want>\"` has an agent fill these in; `hloop task add \"...\"` queues work.")
	}
	fmt.Println("\nNext steps:")
	fmt.Println("  hloop doctor              check your harness is installed")
	fmt.Println("  hloop run                 start the loop")
	fmt.Println("  hloop schedule install    keep it running automatically")
	fmt.Println("  hloop notify setup telegram   (optional) alerts and control from your phone")
	return nil
}

func writeIfMissing(path, content string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return store.WriteFile(path, []byte(content), 0o644)
}

// ---------- adopt ----------

func cmdAdopt(args []string) error {
	fs := newFS("adopt")
	adapterName := fs.String("adapter", "", "harness adapter to do the reading and writing")
	name := fs.String("name", "", "project name (default: folder name)")
	printPrompt := fs.Bool("print-prompt", false, "print the exact instructions and exit")
	interactive := fs.Bool("interactive", false, "run the harness interactively so you can answer its questions")
	noRun := fs.Bool("no-run", false, "create .loop/ and the instructions file, but do not run a harness")
	force := fs.Bool("force", false, "re-run adoption on a project that already has .loop/ (existing documents are edited in place)")
	dir := fs.String("C", "", "project directory")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	root := "."
	if *dir != "" {
		root = *dir
	}
	if len(pos) > 0 {
		root = pos[0]
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a directory", abs)
	}
	d := scaffold.Discover(abs)

	if *printPrompt {
		fmt.Print(scaffold.AdoptPrompt(d))
		return nil
	}
	if d.HasLoop && !*force {
		return fmt.Errorf("%s already has a .loop project; use `hloop status`, or --force to run adoption again (existing documents are kept and edited in place)", abs)
	}

	adName := *adapterName
	if adName == "" {
		adName = scaffold.DetectAdapter()
	}
	ad, err := adapter.Load(adName, "")
	if err != nil {
		return err
	}

	p := store.Project{Root: abs}
	if d.HasLoop && !p.IsTrusted() {
		return store.ErrUntrusted{Root: abs, Changed: p.HasTrustRecord()}
	}
	if !d.HasLoop {
		ans := d.Prefill(*name)
		p, err = scaffold.Create(scaffold.Options{Root: abs, Adapter: adName, Answers: ans})
		if err != nil {
			return err
		}
		reg, err := store.Register(ans.Name, abs)
		if err != nil {
			return err
		}
		if err := p.Trust(); err != nil {
			return err
		}
		fmt.Printf("Created %s (registered as %q)\n", p.Dir(), reg)
	}
	keepTrust := p.PreserveTrust()
	if err := store.WriteFile(p.Path("prompts", "adopter.md"), []byte(scaffold.DefaultPrompt("adopter")), 0o644); err != nil {
		return err
	}
	instrPath := p.Path("adopt-instructions.md")
	if err := store.WriteFile(instrPath, []byte(scaffold.AdoptPrompt(d)), 0o644); err != nil {
		return err
	}
	keepTrust()

	fmt.Printf("Scanned: %d document(s), %d recent commit(s), stack: %s\n", len(d.Docs), len(d.Commits), orNone(d.Stack))
	if !d.IsGit {
		fmt.Println("Warning: this is not a git repository, so the safety guard that reverts out-of-scope edits is off. Consider `git init` first.")
	}
	if d.DirtyFiles > 0 {
		fmt.Printf("Note: %d uncommitted file(s) in the working tree. Adoption does not modify them, but a clean tree makes later review easier.\n", d.DirtyFiles)
	}
	if len(d.SecretLike) > 0 {
		fmt.Printf("Heads up: secret-like files found (%s). They are listed by name only; the agent is told never to read or copy them.\n", strings.Join(d.SecretLike, ", "))
	}

	if *noRun {
		fmt.Printf("\nInstructions written to %s\n", instrPath)
		fmt.Println("Give them to any harness, for example:")
		fmt.Printf("  open your harness in %s and say: \"Read .loop/adopt-instructions.md and follow it exactly.\"\n", abs)
		fmt.Println("(The harness will call `hloop task add`, `hloop decision add`, etc. Make sure `hloop` is on its PATH.)")
		fmt.Println("When it finishes, run: hloop init --verify")
		return nil
	}

	if out, err := ad.CheckInstalled(nil); err != nil {
		return fmt.Errorf("%v\nInstall/sign in to %s first, pick another with --adapter, or use --no-run to get the instructions file for any harness", err, ad.Bin)
	} else if out != "" {
		fmt.Printf("Harness: %s (%s)\n", ad.Name, firstLineOf(out))
	}
	warnPermissions(ad)

	cfg, err := p.LoadConfig()
	if err != nil {
		return err
	}
	cfg.Agents["adopter"] = store.Agent{Adapter: adName, Role: "adopter", Prompt: "prompts/adopter.md", Mode: "loop-only", Trigger: "manual", Session: "fresh", TimeoutMinutes: 60}
	wasTrusted := p.IsTrusted()
	parts, _ := p.FingerprintParts()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *interactive {
		fmt.Println("\nStarting an interactive adoption session...")
		if err := ad.RunInteractive(abs, scaffold.AdoptPrompt(d), cfg.PathExtra, agentEnv(p, "adopter")); err != nil {
			fmt.Println("Could not start an interactive session:", err)
			fmt.Printf("Use the instructions in %s with your harness, or drop --interactive.\n", instrPath)
			return nil
		}
	} else {
		fmt.Println("\nReading your project and writing the loop files (this can take several minutes)...")
		eng := engine.New(p, cfg)
		eng.Exe = exePath()
		eng.Log = os.Stdout
		res := eng.RunAgent(ctx, "adopter", d.AdoptInstruction())
		if res.Class != "ok" {
			fmt.Printf("\nThe harness did not finish (%s).\n", res.Class)
			if res.Tail != "" {
				fmt.Println("Last output:\n" + lastN(res.Tail, 10))
			}
			if res.Class == "rate_limited" {
				fmt.Println("It looks like a usage limit. Run `hloop adopt --force` later; work already written is kept.")
			} else {
				fmt.Printf("Try `hloop adopt --force --interactive`, or use %s with your harness by hand.\n", instrPath)
			}
			return errSilent
		}
	}

	approveSetupChanges(p, parts, wasTrusted)
	if err := printAdoptReport(p); err != nil {
		return err
	}
	offerGate(p, false)
	return nil
}

func printAdoptReport(p store.Project) error {
	l, _ := store.LoadLedger(p)
	fmt.Printf("\nAdoption result: %d finished task(s) recorded, %d queued, %d open decision(s), %d blocker(s).\n",
		l.Count(store.TaskDone), l.Remaining(), len(l.OpenDecisions()), len(l.OpenBlockers()))
	if qs := scaffold.OpenQuestions(p); len(qs) > 0 {
		fmt.Println("\nThings the agent could not determine from the repository (answer with `hloop plan \"...\"`):")
		for _, q := range qs {
			fmt.Println(" -", q)
		}
	}
	if probs := scaffold.Verify(p); len(probs) > 0 {
		fmt.Println("\nStill to do:")
		for _, x := range probs {
			fmt.Println(" -", x)
		}
	}
	noAC := 0
	for _, t := range l.Tasks {
		if (t.Status == store.TaskPending || t.Status == store.TaskInProgress) && len(t.Criteria) == 0 && t.EffKind() == store.KindCode {
			noAC++
		}
	}
	if noAC > 0 {
		fmt.Printf("\n%d queued code task(s) have no acceptance criteria, so the builder would invent its own finish line. Run `hloop spec check`, then `hloop spec --task <ID>` (or `hloop task ac <ID> add`) for the ones that matter.\n", noAC)
	}
	fmt.Printf("\nReview the files in %s, especially PRD.md, GUARDRAILS.md, CURRENT.md and PROGRESS.md.\n", p.Dir())
	fmt.Println("Then: hloop run   (and hloop schedule install to keep it going)")
	return nil
}

func orNone(s string) string {
	if s == "" {
		return "not detected"
	}
	return s
}

func firstLineOf(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func lastN(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// ---------- projects ----------

func cmdProjects(args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	switch sub {
	case "list", "ls":
		reg, err := store.LoadRegistry()
		if err != nil {
			return err
		}
		if len(reg) == 0 {
			fmt.Println("No projects registered. Run `hloop init` or `hloop adopt` in a repository.")
			return nil
		}
		for _, e := range reg {
			p := store.Project{Root: e.Path}
			state := "missing"
			if p.Exists() {
				l, _ := store.LoadLedger(p)
				state = store.EffectiveStatus(p, p.LoadState(), l, nowFn())
			}
			fmt.Printf("%-20s %-12s %s\n", e.Name, state, e.Path)
		}
		return nil
	case "add":
		fs := newFS("projects add")
		nm := fs.String("name", "", "registry name")
		pos, err := parseArgs(fs, args)
		if err != nil {
			return err
		}
		root := "."
		if len(pos) > 0 {
			root = pos[0]
		}
		p, err := store.Find(root)
		if err != nil {
			return err
		}
		cfg, err := p.LoadConfig()
		if err != nil {
			return err
		}
		n := *nm
		if n == "" {
			n = cfg.Name
		}
		reg, err := store.Register(n, p.Root)
		if err != nil {
			return err
		}
		fmt.Printf("Registered %s as %q\n", p.Root, reg)
		return nil
	case "remove", "rm":
		if len(args) != 1 {
			return fmt.Errorf("usage: hloop projects remove <name>")
		}
		if e, err := store.Lookup(args[0]); err == nil {
			_ = e.Untrust()
		}
		if err := store.Unregister(args[0]); err != nil {
			return err
		}
		fmt.Println("Removed from the registry (project files were not touched).")
		return nil
	}
	return fmt.Errorf("usage: hloop projects [list|add [dir]|remove <name>]")
}

// ---------- config ----------

func cmdConfig(args []string) error {
	fs := newFS("config")
	dir := fs.String("C", "", "project directory or name")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	p, err := resolveProject(*dir)
	if err != nil {
		return err
	}
	cfg, err := p.LoadConfig()
	if err != nil {
		return err
	}
	if len(pos) > 0 && pos[0] != "show" {
		defer p.PreserveTrust()()
	}
	if len(pos) == 0 || pos[0] == "show" {
		fmt.Printf("name: %s\nmax_turns_per_run: %d\nturn_pause_seconds: %d\nrate_limit_backoff_minutes: %d\nmax_consecutive_failures: %d\nagent_timeout_minutes: %d\nmax_stalled_turns: %d\n",
			cfg.Name, cfg.Limits.MaxTurnsPerRun, cfg.Limits.TurnPauseSeconds, cfg.Limits.RateLimitBackoffMinutes, cfg.Limits.MaxConsecutiveFailures, cfg.Limits.AgentTimeoutMinutes, cfg.Limits.MaxStalledTurns)
		fmt.Printf("remote_tasks: %s\nauto_resume: %v\ncommit_ledger: %v\nnotify_events: %s\npath_extra: %s\npipeline: %s\n",
			cfg.RemoteTasks, cfg.AutoResume, cfg.CommitLedger, strings.Join(cfg.Notify.Events, ","), strings.Join(cfg.PathExtra, string(os.PathListSeparator)), strings.Join(cfg.Pipeline, " -> "))
		g := cfg.Guards
		fmt.Printf("tdd: %s\ngates: %d (hloop gate list)\nguard.protected_branches: %s\nguard.history_rewrite: %s\nguard.protected_commit: %s\nguard.dependency_change: %s\nguard.mass_delete: %s\nguard.mass_delete_count: %d\n",
			cfg.TDD, len(cfg.Gates), strings.Join(g.ProtectedBranches, ","), g.HistoryRewrite, g.ProtectedCommit, g.DependencyChange, g.MassDelete, g.MassDeleteCount)
		return nil
	}
	if pos[0] != "set" || len(pos) < 3 {
		return fmt.Errorf("usage: hloop config show | hloop config set <key> <value>")
	}
	key, val := pos[1], strings.Join(pos[2:], " ")
	atoi := func() (int, error) {
		n, err := strconv.Atoi(val)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("%s needs a non-negative whole number", key)
		}
		return n, nil
	}
	atob := func() (bool, error) {
		b, err := strconv.ParseBool(val)
		if err != nil {
			return false, fmt.Errorf("%s needs true or false", key)
		}
		return b, nil
	}
	switch key {
	case "name":
		cfg.Name = val
	case "max_turns_per_run":
		n, err := atoi()
		if err != nil || n == 0 {
			return fmt.Errorf("max_turns_per_run must be at least 1")
		}
		cfg.Limits.MaxTurnsPerRun = n
	case "max_budget_usd":
		v, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if err != nil || v < 0 {
			return fmt.Errorf("max_budget_usd must be a non-negative number")
		}
		cfg.Limits.MaxBudgetUSD = v
		if v > 0 {
			if b, ok := cfg.Agents["builder"]; ok {
				if ad, lerr := adapter.Load(b.Adapter, p.Dir()); lerr == nil && ad.CostJSONKey == "" {
					fmt.Fprintf(os.Stderr, "warning: max_budget_usd is NOT enforced for adapter %q (no structured cost_json_key); consider the harness's own budget flags via extra_args\n", ad.Name)
				}
			}
		}
	case "turn_pause_seconds":
		n, err := atoi()
		if err != nil {
			return err
		}
		cfg.Limits.TurnPauseSeconds = n
	case "rate_limit_backoff_minutes":
		n, err := atoi()
		if err != nil {
			return err
		}
		cfg.Limits.RateLimitBackoffMinutes = n
	case "max_consecutive_failures":
		n, err := atoi()
		if err != nil {
			return err
		}
		cfg.Limits.MaxConsecutiveFailures = n
	case "max_stalled_turns":
		if val == "off" {
			cfg.Limits.MaxStalledTurns = -1
			break
		}
		n, err := atoi()
		if err != nil || n == 0 {
			return fmt.Errorf("max_stalled_turns needs a whole number of at least 1, or off")
		}
		cfg.Limits.MaxStalledTurns = n
	case "agent_timeout_minutes":
		n, err := atoi()
		if err != nil {
			return err
		}
		cfg.Limits.AgentTimeoutMinutes = n
	case "remote_tasks":
		if val != "approve" && val != "auto" {
			return fmt.Errorf("remote_tasks must be approve or auto")
		}
		cfg.RemoteTasks = val
	case "auto_resume":
		b, err := atob()
		if err != nil {
			return err
		}
		cfg.AutoResume = b
	case "commit_ledger":
		b, err := atob()
		if err != nil {
			return err
		}
		cfg.CommitLedger = b
	case "notify_events":
		var evs []string
		for _, e := range strings.Split(val, ",") {
			e = strings.TrimSpace(e)
			switch e {
			case "blocker", "complete", "rate_limited", "error", "review", "digest", "check":
				evs = append(evs, e)
			case "":
			default:
				return fmt.Errorf("unknown event %q (blocker, complete, rate_limited, error, review, digest, check)", e)
			}
		}
		cfg.Notify.Events = evs
	case "tdd":
		if val != "on" && val != "off" {
			return fmt.Errorf("tdd must be on or off")
		}
		cfg.TDD = val
		if val == "on" && len(cfg.Gates) == 0 {
			return fmt.Errorf("add a test gate first, so hloop can check the red and green commits: hloop gate add test -- <your test command>")
		}
	case "guard.protected_branches":
		cfg.Guards.ProtectedBranches = []string{}
		for _, b := range strings.Split(val, ",") {
			if b = strings.TrimSpace(b); b != "" && b != "none" {
				cfg.Guards.ProtectedBranches = append(cfg.Guards.ProtectedBranches, b)
			}
		}
	case "guard.history_rewrite", "guard.protected_commit", "guard.dependency_change", "guard.mass_delete":
		if val != store.GuardBlock && val != store.GuardNotify && val != store.GuardOff {
			return fmt.Errorf("%s must be block, notify or off", key)
		}
		switch key {
		case "guard.history_rewrite":
			cfg.Guards.HistoryRewrite = val
		case "guard.protected_commit":
			cfg.Guards.ProtectedCommit = val
		case "guard.dependency_change":
			cfg.Guards.DependencyChange = val
		default:
			cfg.Guards.MassDelete = val
		}
	case "guard.mass_delete_count":
		n, err := atoi()
		if err != nil || n == 0 {
			return fmt.Errorf("guard.mass_delete_count needs a whole number of at least 1")
		}
		cfg.Guards.MassDeleteCount = n
	case "guard.path_scope":
		if val != store.GuardBlock && val != store.GuardNotify && val != store.GuardOff {
			return fmt.Errorf("%s must be block, notify or off", key)
		}
		cfg.Guards.PathScope = val
	case "guard.allowed_paths", "guard.denied_paths":
		var list []string
		for _, p := range strings.Split(val, ",") {
			if s := strings.TrimSpace(p); s != "" {
				list = append(list, s)
			}
		}
		if key == "guard.allowed_paths" {
			cfg.Guards.AllowedPaths = list
		} else {
			cfg.Guards.DeniedPaths = list
		}
	case "sandbox.mode":
		if val != "" && val != "none" && val != "docker" && val != "bwrap" {
			return fmt.Errorf("sandbox.mode must be none, docker, or bwrap")
		}
		cfg.Sandbox.Mode = val
	case "sandbox.image":
		cfg.Sandbox.Image = val
	case "sandbox.network":
		if val != "" && val != "none" && val != "bridge" {
			return fmt.Errorf("sandbox.network must be none or bridge")
		}
		cfg.Sandbox.Network = val
	case "sandbox.skip_permissions":
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "true", "on", "yes", "1":
			cfg.Sandbox.SkipPermissions = true
		case "false", "off", "no", "0":
			cfg.Sandbox.SkipPermissions = false
		default:
			return fmt.Errorf("sandbox.skip_permissions must be true or false")
		}
	case "sandbox.env":
		cfg.Sandbox.Env = nil
		for _, e := range strings.Split(val, ",") {
			if s := strings.TrimSpace(e); s != "" {
				cfg.Sandbox.Env = append(cfg.Sandbox.Env, s)
			}
		}
	case "sandbox.mounts":
		var mounts []string
		for _, m := range strings.Split(val, ",") {
			if s := strings.TrimSpace(m); s != "" {
				mounts = append(mounts, s)
			}
		}
		warns, err := adapter.ValidateSandboxMounts(mounts)
		if err != nil {
			return err
		}
		for _, w := range warns {
			fmt.Fprintf(os.Stderr, "warning: %s\n", w)
		}
		cfg.Sandbox.Mounts = mounts
	case "github.trusted_authors":
		cfg.GitHub.TrustedAuthors = nil
		for _, a := range strings.Split(val, ",") {
			if s := strings.TrimSpace(a); s != "" {
				cfg.GitHub.TrustedAuthors = append(cfg.GitHub.TrustedAuthors, s)
			}
		}
	case "path_extra":
		cfg.PathExtra = nil
		for _, e := range strings.Split(val, string(os.PathListSeparator)) {
			if strings.TrimSpace(e) != "" {
				cfg.PathExtra = append(cfg.PathExtra, strings.TrimSpace(e))
			}
		}
	default:
		return fmt.Errorf("unknown setting %q", key)
	}
	if err := p.SaveConfig(cfg); err != nil {
		return err
	}
	fmt.Println("Saved.")
	return nil
}

// ---------- doctor ----------

func cmdDoctor(args []string) error {
	fs := newFS("doctor")
	dir := fs.String("C", "", "project directory or name")
	fix := fs.Bool("fix", false, "automatically fix safe setup issues (missing test gate, sandbox default)")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	if *fix {
		if err := humanOnly("modify configuration with doctor --fix"); err != nil {
			return err
		}
	}
	bad := 0
	ok := func(f string, a ...any) { fmt.Printf("  ok    %s\n", fmt.Sprintf(f, a...)) }
	warn := func(f string, a ...any) { fmt.Printf("  warn  %s\n", fmt.Sprintf(f, a...)) }
	fail := func(f string, a ...any) { bad++; fmt.Printf("  FAIL  %s\n", fmt.Sprintf(f, a...)) }

	fmt.Printf("hloop %s\n\nSystem\n", version)
	if _, err := exec.LookPath("git"); err != nil {
		fail("git is not installed or not on PATH")
	} else {
		ok("git found")
	}

	g, _ := store.LoadGlobal()
	d := notify.NewDispatcher(nil)
	d.G = g
	if ch := d.Channels(); len(ch) == 0 {
		warn("no phone notifications configured (hloop notify setup ntfy|telegram)")
	} else {
		ok("notifications: %s", strings.Join(ch, ", "))
	}

	p, err := resolveProject(*dir)
	if err != nil {
		fmt.Println("\nProject\n  (no project here: run `hloop init` or `hloop adopt`)")
		return doctorResult(bad)
	}
	fmt.Printf("\nProject %s\n", p.Root)
	cfg, err := p.LoadConfig()
	if err != nil {
		fail("config: %v", err)
		return doctorResult(bad)
	}
	for _, pr := range cfg.Validate() {
		fail("config: %s", pr)
	}
	if len(cfg.Validate()) == 0 {
		ok("config valid; pipeline: %s", strings.Join(cfg.Pipeline, " -> "))
	}
	if engine.IsGitRepo(p.Root) {
		ok("git repository")
	} else {
		warn("not a git repository: commits, review ranges and the loop-only guard are unavailable")
	}
	seen := map[string]bool{}
	trusted := p.IsTrusted()
	if !trusted {
		fail("the loop configuration is not approved (config.json, adapters/ or prompts/ differ from what you approved): no harness was started. Review it with `hloop trust --show`, then `hloop trust`")
	}
	for _, n := range cfg.Pipeline {
		ag := cfg.Agents[n]
		if !trusted {
			break
		}
		if seen[ag.Adapter] {
			continue
		}
		seen[ag.Adapter] = true
		ad, err := adapter.Load(ag.Adapter, p.Dir())
		if err != nil {
			fail("adapter %q: %v", ag.Adapter, err)
			continue
		}
		if out, err := ad.CheckInstalled(cfg.PathExtra); err != nil {
			fail("harness %s: %v", ad.Name, err)
			if ad.Docs != "" {
				fmt.Printf("      install/docs: %s\n", ad.Docs)
			}
		} else {
			ok("harness %s: %s", ad.Name, firstLineOf(out))
			if rb, err := ad.Resolve(cfg.PathExtra); err == nil {
				for _, w := range ad.Warnings(rb) {
					warn("%s", w)
				}
			}
		}
		switch ad.Status {
		case "", "verified":
		case "flags-checked":
			warn("adapter %s: flags match the installed CLI's --help but hloop has not run a full loop with it; try `hloop adapter test %s`", ad.Name, ad.Name)
		default:
			warn("adapter %s is %s: run `hloop adapter test %s` to confirm it works before relying on it", ad.Name, orString(ad.Status, "unverified"), ad.Name)
		}
		if ad.SkipsPermissions {
			warn("%s runs with approval prompts disabled: use a VM/container/dedicated user", ad.Name)
		}
	}
	for _, pr := range scaffold.Verify(p) {
		warn("%s", pr)
	}
	if len(cfg.Gates) == 0 {
		if *fix {
			if gate, found := scaffold.DetectTestGate(p.Root); found {
				keep := p.PreserveTrust()
				cfg.Gates = append(cfg.Gates, gate)
				if serr := p.SaveConfig(cfg); serr == nil {
					keep()
					ok("fixed: added detected %s gate (%s)", gate.Name, strings.Join(gate.Run, " "))
				}
			} else {
				warn("no gates: hloop accepts a finished task on the agent's word (hloop gate add test -- <test command>)")
			}
		} else {
			warn("no gates: hloop accepts a finished task on the agent's word (hloop gate add test -- <test command>)")
		}
	} else {
		var gn []string
		for _, g := range cfg.Gates {
			gn = append(gn, g.Name)
		}
		ok("gates: %s; tdd %s", strings.Join(gn, ", "), cfg.TDD)
	}
	if *fix && (cfg.Sandbox.Mode == "" || cfg.Sandbox.Mode == "none") {
		var detected string
		if _, err := exec.LookPath("bwrap"); err == nil {
			detected = "bwrap"
		} else if _, err := exec.LookPath("docker"); err == nil {
			detected = "docker"
		}
		if detected != "" {
			keep := p.PreserveTrust()
			cfg.Sandbox.Mode = detected
			if serr := p.SaveConfig(cfg); serr == nil {
				keep()
				ok("fixed: enabled sandbox.mode=%s", detected)
			}
		}
	}
	if _, err := os.Stat(p.Path(store.GuardrailsFile)); err != nil {
		warn("no GUARDRAILS.md (hloop init --upgrade adds one)")
	}
	if fs := scaffold.SpecCheck(p, cfg, ""); len(fs) > 0 {
		e := scaffold.CountErrors(fs)
		if e > 0 {
			warn("spec check: %d error(s), %d warning(s) (hloop spec check)", e, len(fs)-e)
		} else {
			warn("spec check: %d warning(s) (hloop spec check)", len(fs))
		}
	} else {
		ok("spec check clean")
	}
	if pl := countProposedLessons(p); pl > 0 {
		warn("%d lesson(s) proposed by agents wait for you (hloop lesson list / approve)", pl)
	}
	name := projectName(p, cfg)
	if sched.Installed(sched.Spec{Kind: "run", Name: name}) {
		ok("scheduled to run automatically")
	} else {
		warn("not scheduled (hloop schedule install)")
	}
	if p.RunActive() {
		ok("a run is active right now")
	}
	if cfg.Limits.MaxBudgetUSD > 0 {
		bName := ""
		if a, ok := cfg.Agents["builder"]; ok && a.Adapter != "" {
			bName = a.Adapter
		} else {
			for _, a := range cfg.Agents {
				if a.Adapter != "" {
					bName = a.Adapter
					break
				}
			}
		}
		if bName != "" {
			if ad, aerr := adapter.Load(bName, p.Dir()); aerr == nil && strings.TrimSpace(ad.CostJSONKey) == "" {
				warn("limits.max_budget_usd is $%.2f but adapter %q has no cost_json_key; spend cannot be enforced automatically", cfg.Limits.MaxBudgetUSD, bName)
			}
		}
	}
	if cfg.Sandbox.Mode != "" && cfg.Sandbox.Mode != "none" {
		runDoctorSandboxSelfTest(cfg.Sandbox, p.Root, ok, warn, fail)
	}
	return doctorResult(bad)
}

func cmdBudget(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop budget status | reset [-C <dir|name>]")
	}
	sub, rest := args[0], args[1:]
	fs := newFS("budget " + sub)
	dir := fs.String("C", "", "project directory or name")
	if _, err := parseArgs(fs, rest); err != nil {
		return err
	}
	p, cfg, err := loadProject(*dir)
	if err != nil {
		return err
	}
	switch sub {
	case "status":
		st := p.LoadState()
		fmt.Printf("Spent: $%.4f", st.SpentUSD)
		if cfg.Limits.MaxBudgetUSD > 0 {
			fmt.Printf(" / $%.2f", cfg.Limits.MaxBudgetUSD)
		}
		fmt.Println()
		return nil
	case "reset":
		if err := humanOnly("reset budget spend"); err != nil {
			return err
		}
		prev := p.LoadState().SpentUSD
		if err := p.UpdateState(func(s *store.State) { s.SpentUSD = 0 }); err != nil {
			return err
		}
		_ = store.AppendAudit(p, store.AuditEvent{
			Actor: "cli", Action: "budget.reset", Project: projectName(p, cfg), Outcome: "ok", Detail: fmt.Sprintf("reset from $%.4f", prev),
		})
		fmt.Printf("Budget spend reset (was $%.4f).\n", prev)
		return nil
	}
	return fmt.Errorf("unknown budget subcommand %q (status or reset)", sub)
}

func runDoctorSandboxSelfTest(sb store.SandboxCfg, root string, ok, warn, fail func(string, ...any)) {
	tool := sb.Mode
	if _, err := exec.LookPath(tool); err != nil {
		fail("sandbox (%s): %s is not installed or not on PATH (install %s or set sandbox.mode none)", sb.Mode, tool, tool)
		return
	}
	if warns, err := adapter.ValidateSandboxMounts(sb.Mounts); err != nil {
		fail("sandbox (%s) mounts: %v", sb.Mode, err)
		return
	} else {
		for _, w := range warns {
			warn("sandbox (%s): %s", sb.Mode, w)
		}
	}
	if sb.Network != "none" {
		warn("sandbox (%s): network is %q (not none); the agent can reach localhost services such as hloop ui or relay", sb.Mode, sb.Network)
	}
	tp := store.TrustPath()
	// Self-test script: (a) runs, (b) trust store not visible, (c) write outside workspace fails, (d) non-root on Unix.
	script := fmt.Sprintf(
		`echo "RUN=ok"; `+
			`if [ -e %q ]; then echo "TRUST=exposed"; else echo "TRUST=hidden"; fi; `+
			`if touch /etc/hloop-sandbox-probe 2>/dev/null; then rm -f /etc/hloop-sandbox-probe; echo "WRITE_OUTSIDE=allowed"; else echo "WRITE_OUTSIDE=blocked"; fi; `+
			`echo "UID=$(id -u 2>/dev/null || echo unknown)"`,
		tp,
	)
	bin, args := adapter.WrapSandbox(sb, root, "sh", []string{"-c", script})
	out, err := exec.Command(bin, args...).CombinedOutput()
	s := string(out)
	if err != nil || !strings.Contains(s, "RUN=ok") {
		fail("sandbox (%s) self-test: failed to execute (%v) — check %s permissions/image", sb.Mode, err, tool)
		return
	}
	ok("sandbox (%s): executes commands", sb.Mode)
	if strings.Contains(s, "TRUST=hidden") {
		ok("sandbox (%s): trust store is not visible inside sandbox", sb.Mode)
	} else {
		fail("sandbox (%s): trust store (%s) is visible inside sandbox — remove overlapping mounts", sb.Mode, tp)
	}
	if strings.Contains(s, "WRITE_OUTSIDE=blocked") {
		ok("sandbox (%s): writes outside workspace are blocked", sb.Mode)
	} else {
		fail("sandbox (%s): writes outside workspace succeeded — ensure read-only rootfs is active", sb.Mode)
	}
	if strings.Contains(s, "UID=0\n") || strings.HasSuffix(strings.TrimSpace(s), "UID=0") {
		fail("sandbox (%s): running as uid 0 (root) — ensure --user mapping is active", sb.Mode)
	} else {
		ok("sandbox (%s): running as non-root user", sb.Mode)
	}
	if engine.IsGitRepo(root) {
		gitScript := `if echo "# probe" >> .git/config 2>/dev/null; then echo "GIT_CFG=writable"; else echo "GIT_CFG=ro"; fi; ` +
			`if touch .git/hooks/hloop-probe 2>/dev/null; then rm -f .git/hooks/hloop-probe; echo "GIT_HOOKS=writable"; else echo "GIT_HOOKS=ro"; fi; ` +
			`if mv .git .git.bak 2>/dev/null; then mv .git.bak .git; echo "GIT_MV=allowed"; else echo "GIT_MV=blocked"; fi`
		gbin, gargs := adapter.WrapSandbox(sb, root, "sh", []string{"-c", gitScript})
		gout, _ := exec.Command(gbin, gargs...).CombinedOutput()
		gs := string(gout)
		if strings.Contains(gs, "GIT_CFG=ro") {
			ok("sandbox (%s): .git/config is read-only inside sandbox", sb.Mode)
		} else {
			fail("sandbox (%s): .git/config is writable inside sandbox — ensure read-only overlay is active", sb.Mode)
		}
		if strings.Contains(gs, "GIT_HOOKS=ro") {
			ok("sandbox (%s): .git/hooks is read-only inside sandbox", sb.Mode)
		} else {
			fail("sandbox (%s): .git/hooks is writable inside sandbox — ensure read-only overlay is active", sb.Mode)
		}
		if strings.Contains(gs, "GIT_MV=blocked") {
			ok("sandbox (%s): renaming .git is blocked inside sandbox", sb.Mode)
		} else {
			fail("sandbox (%s): renaming .git succeeded inside sandbox — check read-only mount overlay", sb.Mode)
		}
	} else {
		ok("sandbox (%s): skipped .git protection checks (not a git repository)", sb.Mode)
	}
}

func countProposedLessons(p store.Project) int {
	l, _ := store.LoadLedger(p)
	return len(l.LessonsWith(store.LessonProposed))
}

func doctorResult(bad int) error {
	if bad > 0 {
		fmt.Printf("\n%d problem(s) found.\n", bad)
		return errSilent
	}
	fmt.Println("\nNo blocking problems.")
	return nil
}

var _ = bufio.NewReader // keep bufio available for future prompts
