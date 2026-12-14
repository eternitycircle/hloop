package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"hloop/internal/adapter"
	"hloop/internal/scaffold"
	"hloop/internal/store"
)

func cmdSetup(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	target := fs.String("C", "", "project directory or name (used with --project)")
	adapterName := fs.String("adapter", "", "default harness adapter (e.g. agy, claude-code)")
	tier := fs.String("tier", "", "default model tier (fast, standard, critical, or none)")
	agents := fs.String("agents", "", "comma-separated default extra agents (e.g. reviewer, or none)")
	sandboxMode := fs.String("sandbox", "", "default sandbox mode (docker, bwrap, or none)")
	skipPerms := fs.Bool("skip-permissions", false, "allow harness --dangerously-skip-permissions")
	projectOnly := fs.Bool("project", false, "update the current project's .loop/config.json instead of global defaults")
	show := fs.Bool("show", false, "show current setup without changing anything")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if *show {
		if *projectOnly {
			p, err := resolveProject(*target)
			if err != nil {
				return err
			}
			cfg, err := p.LoadConfig()
			if err != nil {
				return err
			}
			fmt.Printf("Project: %s (%s)\n", cfg.Name, p.Root)
			fmt.Printf("  sandbox: %s (skip_permissions=%v)\n", orString(cfg.Sandbox.Mode, "none"), cfg.Sandbox.SkipPermissions)
			for _, name := range cfg.Pipeline {
				ag := cfg.Agents[name]
				t := ag.Tier
				if t == "" {
					t = "(default)"
				}
				fmt.Printf("  %-12s adapter=%s  tier=%s  role=%s\n", name, ag.Adapter, t, ag.Role)
			}
			return nil
		}
		ud, err := store.LoadUserDefaults()
		if err != nil {
			return err
		}
		fmt.Printf("Global defaults (%s):\n", store.ConfigHome()+"/defaults.json")
		fmt.Printf("  adapter: %s\n", orString(ud.Adapter, "(auto-detect)"))
		fmt.Printf("  tier:    %s\n", orString(ud.Tier, "(harness default)"))
		fmt.Printf("  sandbox: %s (skip_permissions=%v)\n", orString(ud.SandboxMode, "none"), ud.SkipPermissions)
		if len(ud.Agents) == 0 {
			fmt.Printf("  agents:  builder only\n")
		} else {
			fmt.Printf("  agents:  builder, %s\n", strings.Join(ud.Agents, ", "))
		}
		return nil
	}

	sandboxSet := false
	skipPermsSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "sandbox":
			sandboxSet = true
		case "skip-permissions":
			skipPermsSet = true
		}
	})
	nonInteractive := *adapterName != "" || *tier != "" || *agents != "" || sandboxSet || skipPermsSet

	var curAdapter, curTier, curSandbox string
	var curSkipPerms bool
	var curAgents []string
	var proj store.Project
	var projCfg store.Config

	if *projectOnly {
		var err error
		proj, err = resolveProject(*target)
		if err != nil {
			return err
		}
		projCfg, err = proj.LoadConfig()
		if err != nil {
			return err
		}
		if b, ok := projCfg.Agents["builder"]; ok {
			curAdapter = b.Adapter
			curTier = b.Tier
		}
		curSandbox = projCfg.Sandbox.Mode
		curSkipPerms = projCfg.Sandbox.SkipPermissions
		for _, name := range projCfg.Pipeline {
			if name != "builder" {
				curAgents = append(curAgents, name)
			}
		}
	} else {
		ud, err := store.LoadUserDefaults()
		if err != nil {
			return err
		}
		curAdapter = ud.Adapter
		curTier = ud.Tier
		curAgents = ud.Agents
		curSandbox = ud.SandboxMode
		curSkipPerms = ud.SkipPermissions
	}

	if curAdapter == "" {
		curAdapter = scaffold.DetectAdapter()
	}

	newAdapter := curAdapter
	newTier := curTier
	newAgents := slices.Clone(curAgents)
	newSandbox := curSandbox
	newSkipPerms := curSkipPerms

	if nonInteractive {
		if *adapterName != "" {
			newAdapter = strings.TrimSpace(*adapterName)
		}
		if *tier != "" {
			t := strings.TrimSpace(strings.ToLower(*tier))
			if t == "none" || t == "default" {
				newTier = ""
			} else {
				newTier = t
			}
		}
		if *agents != "" {
			newAgents = parseExtraAgents(*agents)
		}
		if sandboxSet {
			newSandbox = strings.ToLower(strings.TrimSpace(*sandboxMode))
		}
		if skipPermsSet {
			newSkipPerms = *skipPerms
		}
	} else {
		in := bufio.NewReader(os.Stdin)
		installed := detectInstalledAdapters()
		if len(installed) > 0 {
			fmt.Printf("Detected harnesses: %s\n", strings.Join(installed, ", "))
		}
		newAdapter = promptDefault(in, "Default harness adapter", curAdapter)
		newTier = promptDefault(in, "Default model tier (fast / standard / critical / none)", orString(curTier, "standard"))
		if strings.EqualFold(newTier, "none") || strings.EqualFold(newTier, "default") {
			newTier = ""
		}
		curExtra := "none"
		if len(curAgents) > 0 {
			curExtra = strings.Join(curAgents, ",")
		}
		rawAgents := promptDefault(in, "Default extra agents (e.g. reviewer, or none)", curExtra)
		newAgents = parseExtraAgents(rawAgents)
		defSandbox := curSandbox
		if defSandbox == "" {
			if _, err := exec.LookPath("docker"); err == nil {
				defSandbox = "docker"
			} else if _, err := exec.LookPath("bwrap"); err == nil {
				defSandbox = "bwrap"
			} else {
				defSandbox = "none"
			}
		}
		newSandbox = strings.ToLower(strings.TrimSpace(promptDefault(in, "Default sandbox mode (docker / bwrap / none)", defSandbox)))
		defSkip := "no"
		if curSkipPerms {
			defSkip = "yes"
		}
		rawSkip := strings.ToLower(strings.TrimSpace(promptDefault(in, "Allow --dangerously-skip-permissions? (yes / no)", defSkip)))
		newSkipPerms = rawSkip == "yes" || rawSkip == "y" || rawSkip == "true"
	}

	// Validate adapter, tier, and sandbox mode.
	if _, err := adapter.Load(newAdapter, ""); err != nil {
		return fmt.Errorf("unknown adapter %q: %w", newAdapter, err)
	}
	if newTier != "" && newTier != "fast" && newTier != "standard" && newTier != "critical" {
		return fmt.Errorf("invalid tier %q (use fast, standard, critical, or none)", newTier)
	}
	if newSandbox != "" && newSandbox != "none" && newSandbox != "docker" && newSandbox != "bwrap" {
		return fmt.Errorf("invalid sandbox mode %q (use docker, bwrap, or none)", newSandbox)
	}

	if *projectOnly {
		trusted := proj.IsTrusted()
		b := projCfg.Agents["builder"]
		b.Adapter = newAdapter
		b.Tier = newTier
		projCfg.Agents["builder"] = b
		projCfg.Sandbox.Mode = newSandbox
		projCfg.Sandbox.SkipPermissions = newSkipPerms
		for _, extra := range newAgents {
			if extra == "reviewer" {
				if _, ok := projCfg.Agents["reviewer"]; !ok {
					projCfg.Agents["reviewer"] = store.Agent{
						Adapter: newAdapter,
						Role:    "reviewer",
						Tier:    newTier,
						Prompt:  "prompts/reviewer.md",
						Mode:    "loop-only",
						Trigger: "after_milestone",
						Session: "fresh",
					}
					projCfg.Pipeline = append(projCfg.Pipeline, "reviewer")
				}
			}
		}
		if err := proj.SaveConfig(projCfg); err != nil {
			return err
		}
		if trusted {
			if err := proj.Trust(); err != nil {
				return err
			}
		}
		fmt.Printf("Updated %s (adapter: %s, tier: %s, sandbox: %s)\n", proj.Path("config.json"), newAdapter, orString(newTier, "default"), orString(newSandbox, "none"))
		return nil
	}

	ud := store.UserDefaults{
		Adapter:         newAdapter,
		Tier:            newTier,
		Agents:          newAgents,
		SandboxMode:     newSandbox,
		SkipPermissions: newSkipPerms,
	}
	if err := store.SaveUserDefaults(ud); err != nil {
		return err
	}
	fmt.Printf("Saved global defaults to %s/defaults.json (adapter: %s, tier: %s, sandbox: %s", store.ConfigHome(), newAdapter, orString(newTier, "default"), orString(newSandbox, "none"))
	if len(newAgents) > 0 {
		fmt.Printf(", extra agents: %s", strings.Join(newAgents, ", "))
	}
	fmt.Println(")")
	return nil
}

func promptDefault(r *bufio.Reader, label, def string) string {
	fmt.Printf("%s [%s]: ", label, def)
	line, _ := r.ReadString('\n')
	line = strings.TrimSpace(line)
	if line == "" {
		return def
	}
	return line
}

func parseExtraAgents(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "none") {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(strings.ToLower(part))
		if p == "" || p == "none" || p == "builder" {
			continue
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

func detectInstalledAdapters() []string {
	var found []string
	for _, name := range adapter.List("") {
		a, err := adapter.Load(name, "")
		if err == nil && a.Bin != "" {
			if _, err := exec.LookPath(a.Bin); err == nil {
				found = append(found, a.Name)
			}
		}
	}
	return found
}
