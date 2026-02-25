---
name: gh-pr-reviews
description: Use this skill when you need to review a GitHub PR, fetch PR review comments, or understand PR feedback. This skill should be used when the user asks to "review a PR", "get PR reviews", "show PR comments", "what did reviewers say", or needs to analyze pull request feedback.
---

# gh-pr-reviews

Fetch PR reviews, inline comments, and conversation comments from GitHub. Output is compact markdown optimized for LLM context.

## Prerequisites

Install the GitHub CLI extension:

```bash
gh extension install Nittarab/gh-pr-reviews
```

## Commands

```bash
# Auto-detect from current branch
gh pr-reviews

# Explicit repo and PR
gh pr-reviews owner/repo 42

# List reviewers
gh pr-reviews --reviewers owner/repo 42

# Single reviewer, last review only
gh pr-reviews --reviewer <login> --last 1 owner/repo 42

# No conversation comments
gh pr-reviews --no-comments owner/repo 42

# Include resolved threads
gh pr-reviews --resolved owner/repo 42

# Request review from users
gh pr-reviews --request-review alice,bob owner/repo 42
```

## Flags

| Flag | Description |
|------|-------------|
| `--reviewer <login>` | Filter to one reviewer |
| `--last <N>` | Last N reviews per reviewer |
| `--reviewers` | Summary table of reviewers |
| `--no-comments` | Hide conversation comments |
| `--resolved` | Show resolved threads |

## Workflow

When asked to review or fetch PR feedback:

1. Run `gh pr-reviews --reviewers owner/repo <number>` to see who reviewed
2. Run `gh pr-reviews owner/repo <number>` to get all reviews
3. Use `--reviewer` and `--last` to narrow down if the PR has many reviews
4. Analyze the output and summarize findings for the user
