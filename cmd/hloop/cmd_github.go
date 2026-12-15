package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"hloop/internal/store"
)

type ghIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	URL    string `json:"url"`
}

func validateGitHubImportOpts(limit int, label string) error {
	if limit < 1 || limit > 100 {
		return fmt.Errorf("--limit must be between 1 and 100")
	}
	if strings.HasPrefix(strings.TrimSpace(label), "-") {
		return fmt.Errorf("invalid --label %q", label)
	}
	return nil
}

func importGitHubIssues(p store.Project, cfg store.Config, issues []ghIssue) (int, error) {
	status := store.TaskProposed
	if cfg.RemoteTasks == "auto" {
		status = store.TaskPending
	}
	added := 0
	err := store.UpdateLedger(p, func(l *store.Ledger) error {
		existing := map[string]bool{}
		for _, t := range l.Tasks {
			existing[t.Title] = true
		}
		for _, iss := range issues {
			title := fmt.Sprintf("GH#%d: %s", iss.Number, iss.Title)
			if existing[title] {
				continue
			}
			detail := strings.TrimSpace(iss.URL + "\n\n" + iss.Body)
			l.AddTask(title, detail, "github", status, false)
			existing[title] = true
			added++
		}
		return nil
	})
	return added, err
}

func cmdGitHub(args []string) error {
	if err := humanOnly("use GitHub integration"); err != nil {
		return err
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop github import [--label <label>] [--limit 10] | pr [--draft] [--base main]")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "import":
		fs := newFS("github import")
		dir := fs.String("C", "", "project directory or name")
		label := fs.String("label", "", "filter issues by label")
		limit := fs.Int("limit", 10, "maximum number of issues to import (1-100)")
		if _, err := parseArgs(fs, rest); err != nil {
			return err
		}
		if err := validateGitHubImportOpts(*limit, *label); err != nil {
			return err
		}
		p, cfg, err := loadProject(*dir)
		if err != nil {
			return err
		}
		ghArgs := []string{"issue", "list", "--state", "open", "--limit", strconv.Itoa(*limit), "--json", "number,title,body,url"}
		if strings.TrimSpace(*label) != "" {
			ghArgs = append(ghArgs, "--label", strings.TrimSpace(*label))
		}
		cmd := exec.Command("gh", ghArgs...)
		cmd.Dir = p.Root
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("gh issue list: %v: %s", err, strings.TrimSpace(string(out)))
		}
		var issues []ghIssue
		if err := json.Unmarshal(out, &issues); err != nil {
			return fmt.Errorf("parse gh issues: %w", err)
		}
		added, err := importGitHubIssues(p, cfg, issues)
		if err != nil {
			return err
		}
		fmt.Printf("Imported %d GitHub issue(s) into %s\n", added, p.Path("ledger.json"))
		return nil

	case "pr":
		fs := newFS("github pr")
		dir := fs.String("C", "", "project directory or name")
		draft := fs.Bool("draft", false, "create as draft PR")
		base := fs.String("base", "", "base branch (default repo default)")
		if _, err := parseArgs(fs, rest); err != nil {
			return err
		}
		if strings.HasPrefix(strings.TrimSpace(*base), "-") {
			return fmt.Errorf("invalid --base %q", *base)
		}
		p, _, err := loadProject(*dir)
		if err != nil {
			return err
		}
		ghArgs := []string{"pr", "create", "--fill"}
		if *draft {
			ghArgs = append(ghArgs, "--draft")
		}
		if strings.TrimSpace(*base) != "" {
			ghArgs = append(ghArgs, "--base", strings.TrimSpace(*base))
		}
		cmd := exec.Command("gh", ghArgs...)
		cmd.Dir = p.Root
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("gh pr create: %v: %s", err, strings.TrimSpace(string(out)))
		}
		fmt.Println(strings.TrimSpace(string(out)))
		return nil
	}
	return fmt.Errorf("unknown github subcommand %q (import or pr)", sub)
}
