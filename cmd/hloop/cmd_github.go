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

func cmdGitHub(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop github import [--label <label>] [--limit 10] | pr [--draft] [--base main]")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "import":
		fs := newFS("github import")
		dir := fs.String("C", "", "project directory or name")
		label := fs.String("label", "", "filter issues by label")
		limit := fs.Int("limit", 10, "maximum number of issues to import")
		if _, err := parseArgs(fs, rest); err != nil {
			return err
		}
		p, _, err := loadProject(*dir)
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
		added := 0
		if err := store.UpdateLedger(p, func(l *store.Ledger) error {
			for _, iss := range issues {
				title := fmt.Sprintf("GH#%d: %s", iss.Number, iss.Title)
				detail := strings.TrimSpace(iss.URL + "\n\n" + iss.Body)
				l.AddTask(title, detail, "github", store.TaskPending, false)
				added++
			}
			return nil
		}); err != nil {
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
