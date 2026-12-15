package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"hloop/internal/store"
)

type ghAuthor struct {
	Login string `json:"login"`
}

type ghIssue struct {
	Number            int      `json:"number"`
	Title             string   `json:"title"`
	Body              string   `json:"body"`
	URL               string   `json:"url"`
	AuthorAssociation string   `json:"authorAssociation"`
	Author            ghAuthor `json:"author"`
}

const (
	maxGitHubTitleLen = 200
	maxGitHubBodyLen  = 4000
)

func sanitizeUntrustedText(s string, maxLen int) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r == '\n' || r == '\t' || r >= 0x20 && r != 0x7f {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if maxLen > 0 && len(out) > maxLen {
		out = out[:maxLen] + " [truncated]"
	}
	return out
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

type ghImportOpts struct {
	AllowAuthors []string
	AllAuthors   bool
}

func importGitHubIssues(p store.Project, cfg store.Config, issues []ghIssue, opts ghImportOpts) (int, int, error) {
	trusted := map[string]bool{}
	for _, a := range cfg.GitHub.TrustedAuthors {
		if s := strings.ToLower(strings.TrimSpace(a)); s != "" {
			trusted[s] = true
		}
	}
	for _, a := range opts.AllowAuthors {
		if s := strings.ToLower(strings.TrimSpace(a)); s != "" {
			trusted[s] = true
		}
	}

	added, skipped := 0, 0
	err := store.UpdateLedger(p, func(l *store.Ledger) error {
		seenURL := map[string]bool{}
		for _, t := range l.Tasks {
			for _, line := range strings.Split(t.Detail, "\n") {
				if strings.HasPrefix(line, "https://") || strings.HasPrefix(line, "http://") {
					seenURL[strings.TrimSpace(line)] = true
				}
			}
		}
		for _, iss := range issues {
			u := strings.TrimSpace(iss.URL)
			if u != "" && seenURL[u] {
				continue
			}
			login := strings.TrimSpace(iss.Author.Login)
			isOwner := strings.EqualFold(strings.TrimSpace(iss.AuthorAssociation), "OWNER")
			isTrusted := (login != "" && trusted[strings.ToLower(login)]) || (len(trusted) == 0 && isOwner)
			if !isTrusted && !opts.AllAuthors {
				skipped++
				continue
			}
			cleanTitle := sanitizeUntrustedText(iss.Title, maxGitHubTitleLen)
			cleanBody := sanitizeUntrustedText(iss.Body, maxGitHubBodyLen)
			title := fmt.Sprintf("GH#%d: %s", iss.Number, cleanTitle)
			var detail strings.Builder
			if !isTrusted {
				if login == "" {
					login = "unknown"
				}
				fmt.Fprintf(&detail, "[untrusted author: %s]\n", login)
			}
			if u != "" {
				detail.WriteString(u + "\n\n")
			}
			detail.WriteString(cleanBody)
			// GitHub issues are ALWAYS created as TaskProposed regardless of remote_tasks.
			l.AddTask(title, strings.TrimSpace(detail.String()), "github", store.TaskProposed, false)
			if u != "" {
				seenURL[u] = true
			}
			added++
		}
		return nil
	})
	return added, skipped, err
}

type ghStringList []string

func (s *ghStringList) String() string { return strings.Join(*s, ",") }
func (s *ghStringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func cmdGitHub(args []string) error {
	if err := humanOnly("use GitHub integration"); err != nil {
		return err
	}
	if len(args) == 0 {
		return fmt.Errorf("usage: hloop github import [--label <label>] [--limit 10] [--allow-author <login>] [--all-authors] | pr [--draft] [--base main]")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "import":
		fs := newFS("github import")
		dir := fs.String("C", "", "project directory or name")
		label := fs.String("label", "", "filter issues by label")
		limit := fs.Int("limit", 10, "maximum number of issues to import (1-100)")
		allAuthors := fs.Bool("all-authors", false, "import issues from any author (marked untrusted, still proposed)")
		var allowAuthors ghStringList
		fs.Var(&allowAuthors, "allow-author", "allow issues from this GitHub login (repeatable)")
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
		ghArgs := []string{"issue", "list", "--state", "open", "--limit", strconv.Itoa(*limit), "--json", "number,title,body,url,author,authorAssociation"}
		if strings.TrimSpace(*label) != "" {
			ghArgs = append(ghArgs, "--label", strings.TrimSpace(*label))
		}
		cmd := exec.Command("gh", ghArgs...)
		cmd.Dir = p.Root
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("gh issue list: %v: %s", err, strings.TrimSpace(stderr.String()))
		}
		var issues []ghIssue
		if err := json.Unmarshal(out, &issues); err != nil {
			return fmt.Errorf("parse gh issues: %w", err)
		}
		added, skipped, err := importGitHubIssues(p, cfg, issues, ghImportOpts{
			AllowAuthors: allowAuthors,
			AllAuthors:   *allAuthors,
		})
		if err != nil {
			return err
		}
		fmt.Printf("Imported %d GitHub issue(s) as proposed into %s", added, p.Path("ledger.json"))
		if skipped > 0 {
			fmt.Printf(" (%d skipped from untrusted authors; use --allow-author or --all-authors)", skipped)
		}
		fmt.Println()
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
