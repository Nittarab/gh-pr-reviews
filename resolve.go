package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/cli/go-gh/v2"
	"github.com/cli/go-gh/v2/pkg/repository"
)

// PRTarget holds the resolved owner, repo, and PR number.
type PRTarget struct {
	Owner  string
	Repo   string
	Number int
}

// ResolvePR determines the target PR from positional args or auto-detection.
// With 0 args: auto-detect from current repo and branch.
// With 2 args: parse owner/repo and PR number.
func ResolvePR(args []string) (*PRTarget, error) {
	switch len(args) {
	case 0:
		return autoDetectPR()
	case 2:
		return parsePRArgs(args[0], args[1])
	default:
		return nil, fmt.Errorf("expected 0 or 2 positional arguments, got %d\nUsage: gh pr-reviews [owner/repo] [pr_number]", len(args))
	}
}

// autoDetectPR resolves the PR from the current git repo and branch.
func autoDetectPR() (*PRTarget, error) {
	// Resolve current repository
	repo, err := repository.Current()
	if err != nil {
		return nil, fmt.Errorf("could not detect repository: %w\nRun from a git repo or specify owner/repo and PR number explicitly", err)
	}

	// Use gh CLI to find the PR for the current branch
	stdout, _, err := gh.Exec("pr", "view", "--json", "number,title")
	if err != nil {
		return nil, fmt.Errorf("no PR found for current branch: %w\nMake sure you're on a branch with an open PR, or specify owner/repo and PR number explicitly", err)
	}

	var prInfo struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &prInfo); err != nil {
		return nil, fmt.Errorf("failed to parse PR info: %w", err)
	}

	if prInfo.Number == 0 {
		return nil, fmt.Errorf("no PR number found for current branch")
	}

	return &PRTarget{
		Owner:  repo.Owner,
		Repo:   repo.Name,
		Number: prInfo.Number,
	}, nil
}

// parsePRArgs parses explicit owner/repo and PR number arguments.
func parsePRArgs(repoArg, prArg string) (*PRTarget, error) {
	parts := strings.SplitN(repoArg, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, fmt.Errorf("invalid repository format %q, expected owner/repo", repoArg)
	}

	num, err := strconv.Atoi(prArg)
	if err != nil || num <= 0 {
		return nil, fmt.Errorf("invalid PR number %q, expected a positive integer", prArg)
	}

	return &PRTarget{
		Owner:  parts[0],
		Repo:   parts[1],
		Number: num,
	}, nil
}
