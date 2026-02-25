# gh-pr-reviews - Implementation Plan

## Overview

A GitHub CLI extension that fetches and displays PR reviews, inline comments, and conversation comments with powerful filtering and grouping capabilities.

- **Repository**: https://github.com/Nittarab/gh-pr-reviews
- **Inspired by**: https://github.com/bstncartwright/gh-pr-comments/

## Project Setup

| Property        | Value                                    |
| --------------- | ---------------------------------------- |
| **Repo**        | `github.com/Nittarab/gh-pr-reviews`      |
| **Module**      | `github.com/Nittarab/gh-pr-reviews`      |
| **Binary**      | `gh-pr-reviews`                          |
| **Invocation**  | `gh pr-reviews [flags] [owner/repo] [pr_number]` |
| **Go version**  | 1.21+                                    |
| **Key dep**     | `github.com/cli/go-gh/v2` (REST client, GraphQL client, repo resolution, auth, terminal) |

## File Structure

```
gh-pr-reviews/
  .gitignore
  .github/workflows/release.yml   # Cross-compilation on tag push
  go.mod
  go.sum
  main.go         # Entry point: flag parsing, orchestration
  api.go          # GraphQL + REST API calls with pagination
  model.go        # Data types + grouping/ordering logic
  format.go       # Terminal-aware output (markdown for TTY, plain for pipe)
  resolve.go      # PR resolution: auto-detect via gh.Exec("pr","view",...) or parse args
  docs/
    plan.md       # This file
```

## CLI Interface

```
gh pr-reviews [flags] [owner/repo] [pr_number]
```

### Positional Arguments

- **0 args**: Auto-detect repo from `repository.Current()` + PR from `gh.Exec("pr", "view", "--json", "number")`
- **2 args**: Explicit `owner/repo` and `pr_number`

### Flags

| Flag              | Type   | Default | Description                                              |
| ----------------- | ------ | ------- | -------------------------------------------------------- |
| `--reviewer`      | string | (none)  | Show only reviews/comments from this reviewer            |
| `--last`          | int    | 0 (all) | Show only the N most recent reviews per reviewer         |
| `--reviewers`     | bool   | false   | List mode: print reviewers summary table and exit        |
| `--no-comments`   | bool   | false   | Suppress conversation-level comments                     |
| `--resolved`      | bool   | false   | Include resolved threads (hidden by default)             |
| `--format`        | string | `md`    | Output format: `md` (LLM-optimized markdown, default), `pretty` (styled terminal), `json` (machine-readable) |

## API Strategy: Hybrid REST + GraphQL

### Why GraphQL?

The "resolved" status for review conversation threads is **only available via GraphQL**. The REST API has no concept of review threads or their resolved status. Using GraphQL gives us:

- `isResolved` on `PullRequestReviewThread` natively
- Native thread grouping (no manual `in_reply_to_id` correlation)
- `isOutdated` status for free
- `resolvedBy` information
- Reviews, threads, and comments in a single query with nested pagination

### Primary GraphQL Query

```graphql
query($owner: String!, $repo: String!, $pr: Int!) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $pr) {
      reviews(first: 100) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          author { login }
          state
          body
          submittedAt
          commitId: commit { oid }
        }
      }
      reviewThreads(first: 100) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          isResolved
          isCollapsed
          isOutdated
          resolvedBy { login }
          path
          line
          startLine
          diffSide
          subjectType
          comments(first: 100) {
            nodes {
              id
              body
              author { login }
              createdAt
              outdated
              path
              line
              startLine
              pullRequestReview { id }
            }
          }
        }
      }
      comments(first: 100) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          author { login }
          body
          createdAt
        }
      }
    }
  }
}
```

### Pagination Strategy

Cursor-based GraphQL pagination for all top-level connections:

```go
variables["endCursor"] = (*graphql.String)(nil) // nil for first page
for {
    err := client.Query("PRReviews", &query, variables)
    // process results...
    if !query.Repository.PullRequest.Reviews.PageInfo.HasNextPage {
        break
    }
    variables["endCursor"] = graphql.String(
        query.Repository.PullRequest.Reviews.PageInfo.EndCursor,
    )
}
```

**Nested pagination caveat**: The nested `comments(first: 100)` inside each `reviewThread` is not paginated in v1. GitHub review threads rarely exceed 100 comments. If they do, a warning is emitted to stderr. Nested pagination would require per-thread follow-up queries, which is a v2 enhancement.

### Thread-to-Review Association

A `ReviewThread` is associated with its parent `Review` via the `pullRequestReview { id }` field on the **first comment** in the thread. Reply comments from other reviewers still belong to the thread but the thread is grouped under the original reviewer's review. This matches GitHub's own UI behavior.

### Error Handling

- **Auth failures**: Detected from GraphQL error response, print actionable message ("run `gh auth login`")
- **Rate limits**: Check `X-RateLimit-Remaining` header, warn on low limits, fail gracefully on 403
- **No PR on branch**: When `gh pr view` fails, print "No PR found for current branch" and exit 1
- **Partial responses**: GraphQL can return partial data with errors -- process what we got, warn about missing data on stderr

## Data Model

```go
type Review struct {
    ID          string
    User        string
    State       string    // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED, PENDING
    Body        string
    SubmittedAt time.Time
    CommitID    string
    Threads     []ReviewThread  // inline comment threads belonging to this review
    Order       int             // per-reviewer sequential number (1, 2, 3...)
    GlobalOrder int             // global sequential number across all reviewers
}

type ReviewThread struct {
    ID          string
    IsResolved  bool
    IsOutdated  bool
    ResolvedBy  string
    Path        string
    Line        int
    StartLine   int
    DiffSide    string
    SubjectType string
    Comments    []ReviewComment
}

type ReviewComment struct {
    ID        string
    User      string
    Body      string
    Path      string
    Line      int
    StartLine int
    CreatedAt time.Time
    Outdated  bool
    ReviewID  string    // links comment to parent review
}

type IssueComment struct {
    ID        string
    User      string
    Body      string
    CreatedAt time.Time
}

type ReviewerSummary struct {
    Login       string
    ReviewCount int
    LatestState string
    LatestDate  time.Time
}
```

## Processing Pipeline

1. **Resolve** PR target (auto-detect or explicit args)
2. **Fetch** all data via GraphQL (reviews, review threads with comments, issue/conversation comments)
3. **Associate** review threads with their parent review via `pullRequestReview.id`
4. **Filter out** resolved threads by default (unless `--resolved` is passed)
5. **Group** reviews by reviewer login
6. **Order** reviews chronologically within each reviewer group, assign `Order` (1-based per reviewer) and `GlobalOrder` (1-based overall)
7. **Filter** -- if `--reviewer`: keep only that reviewer's group. If `--last N`: for each reviewer, keep only the last N reviews.
8. **Render** output

## Output Formats

### Default Mode: LLM-optimized Markdown (`--format md`)

Designed for minimal token usage when piped into an LLM context. This is the primary use case.

```
# PR #42: Refactor API layer (Nittarab/my-repo)

## @alice [CHANGES_REQUESTED] 2024-01-15
Please fix the error handling.

- file1.go:42 — Rename this variable to be more descriptive
- pkg/api.go:10-15 — This function needs error handling

## @alice [APPROVED] 2024-01-17
LGTM!

## @bob [COMMENTED] 2024-01-16
A few suggestions below.

- main.go:5 — Consider using cobra for CLI parsing

## Conversation
@alice (2024-01-14): Created this PR to refactor the API layer...
@bob (2024-01-15): Can you add benchmarks?
```

Token-saving design choices:
- `file:line` instead of `file (line X)`
- No review numbering -- chronological order is sufficient
- State in brackets `[APPROVED]` on same line as author
- No horizontal rules or redundant sub-headers
- Inline comments as flat dash list, no `#### Inline Comments` header
- Resolved threads: `[RESOLVED]` suffix on the line item

### With `--resolved` Flag

Resolved threads are included with a suffix:

```
- pkg/api.go:10-15 [RESOLVED by @alice] — This function needs error handling
```

### `--reviewers` List Mode

Uses `tableprinter` for TTY-aware columns:

```
Reviewers for Nittarab/my-repo #42:

REVIEWER    REVIEWS  LATEST STATE        LATEST DATE
@alice      2        APPROVED            2024-01-17
@bob        1        COMMENTED           2024-01-16
```

### Future Formats (v2)

- `--format pretty`: Styled terminal output using glamour for rendered markdown
- `--format json`: Machine-readable JSON for scripting and tool integration

## Technology & Dependencies

### go-gh v2 Usage

| Package | Import | Purpose |
|---------|--------|---------|
| Root | `github.com/cli/go-gh/v2` | Shell out to `gh` commands (PR auto-detection) |
| API | `github.com/cli/go-gh/v2/pkg/api` | GraphQL client (reviews, threads) |
| Repository | `github.com/cli/go-gh/v2/pkg/repository` | Resolve current repo context |
| Term | `github.com/cli/go-gh/v2/pkg/term` | Terminal detection (TTY, color) |
| TablePrinter | `github.com/cli/go-gh/v2/pkg/tableprinter` | Column-formatted output for `--reviewers` mode |

### Authentication

Handled automatically by `go-gh`:
1. `GH_TOKEN` environment variable (highest priority)
2. `GH_HOST` environment variable for host determination
3. Stored OAuth token from `gh auth login`

## Release & Distribution

### Binary Naming Convention

Release assets follow the pattern:
```
gh-pr-reviews-<os>-<arch>[.exe]
```

Targets:
- `darwin-amd64`, `darwin-arm64`
- `linux-amd64`, `linux-arm64`
- `windows-amd64`

### Release Workflow

`.github/workflows/release.yml` triggers on `v*` tag push and cross-compiles using GitHub Actions.

```bash
git tag v1.0.0
git push origin v1.0.0
# GitHub Actions builds and creates the release automatically
```

### Installation

```bash
gh extension install Nittarab/gh-pr-reviews
```

### Development

```bash
# Build locally
go build -o gh-pr-reviews

# Install locally for testing
gh extension install .

# Test
gh pr-reviews Nittarab/some-repo 42
gh pr-reviews --reviewers
gh pr-reviews --reviewer alice --last 1
```

## Key Design Decisions

1. **GraphQL over REST** -- Required for `isResolved` thread status. Also gives us native thread grouping and richer data in fewer API calls.

2. **LLM-optimized output by default** -- The primary use case is piping PR review data into an LLM context. Output is compact markdown with minimal token waste: `file:line` notation, inline state brackets, no redundant headers.

3. **Resolved threads hidden by default** -- Keeps output focused on actionable feedback. Use `--resolved` to include them.

4. **Conversation comments shown by default** -- Gives full context. Use `--no-comments` to suppress.

5. **Chronological ordering within reviewer groups** -- Reviews are ordered by time within each reviewer's section. No explicit numbering -- chronological order is sufficient and saves tokens.

6. **go-gh library** -- Official GitHub-maintained library. Handles auth, API clients, terminal detection, and repo resolution automatically.

7. **Thread ownership by first comment** -- A thread belongs to the review that created its first comment. Replies from other reviewers remain in the thread but don't create separate review entries.

## GraphQL API Reference

### Key Types

- `PullRequestReviewThread.isResolved` (`Boolean!`) -- Whether thread is resolved
- `PullRequestReviewThread.isOutdated` (`Boolean!`) -- Whether thread is outdated by newer changes
- `PullRequestReviewThread.resolvedBy` (`User`) -- Who resolved the thread
- `PullRequestReview.state` -- `APPROVED`, `CHANGES_REQUESTED`, `COMMENTED`, `DISMISSED`, `PENDING`
- `PullRequestReviewComment.outdated` (`Boolean!`) -- Whether individual comment is outdated

### REST API (for reference, not primary)

These REST endpoints exist but lack resolved status:
- `GET /repos/{owner}/{repo}/pulls/{pr}/reviews` -- List reviews
- `GET /repos/{owner}/{repo}/pulls/{pr}/comments` -- List inline comments (no thread grouping)
- `GET /repos/{owner}/{repo}/issues/{pr}/comments` -- List conversation comments
- `GET /repos/{owner}/{repo}/pulls/{pr}/reviews/{review_id}/comments` -- Comments for a specific review
