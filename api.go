package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

// graphqlQuery is the primary query to fetch all PR review data.
const graphqlQuery = `
query($owner: String!, $repo: String!, $pr: Int!, $reviewsCursor: String, $threadsCursor: String, $commentsCursor: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $pr) {
      title
      reviews(first: 100, after: $reviewsCursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          author { login }
          state
          body
          submittedAt
          commit { oid }
        }
      }
      reviewThreads(first: 100, after: $threadsCursor) {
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
      comments(first: 100, after: $commentsCursor) {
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
`

// graphqlResponse maps the GraphQL response structure.
type graphqlResponse struct {
	Repository struct {
		PullRequest struct {
			Title   string `json:"title"`
			Reviews struct {
				PageInfo pageInfo    `json:"pageInfo"`
				Nodes    []gqlReview `json:"nodes"`
			} `json:"reviews"`
			ReviewThreads struct {
				PageInfo pageInfo          `json:"pageInfo"`
				Nodes    []gqlReviewThread `json:"nodes"`
			} `json:"reviewThreads"`
			Comments struct {
				PageInfo pageInfo          `json:"pageInfo"`
				Nodes    []gqlIssueComment `json:"nodes"`
			} `json:"comments"`
		} `json:"pullRequest"`
	} `json:"repository"`
}

type pageInfo struct {
	HasNextPage bool   `json:"hasNextPage"`
	EndCursor   string `json:"endCursor"`
}

type gqlReview struct {
	ID     string `json:"id"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	State       string `json:"state"`
	Body        string `json:"body"`
	SubmittedAt string `json:"submittedAt"`
	Commit      struct {
		OID string `json:"oid"`
	} `json:"commit"`
}

type gqlReviewThread struct {
	ID          string `json:"id"`
	IsResolved  bool   `json:"isResolved"`
	IsCollapsed bool   `json:"isCollapsed"`
	IsOutdated  bool   `json:"isOutdated"`
	ResolvedBy  *struct {
		Login string `json:"login"`
	} `json:"resolvedBy"`
	Path        string `json:"path"`
	Line        int    `json:"line"`
	StartLine   int    `json:"startLine"`
	DiffSide    string `json:"diffSide"`
	SubjectType string `json:"subjectType"`
	Comments    struct {
		Nodes []gqlReviewComment `json:"nodes"`
	} `json:"comments"`
}

type gqlReviewComment struct {
	ID     string `json:"id"`
	Body   string `json:"body"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	CreatedAt         string `json:"createdAt"`
	Outdated          bool   `json:"outdated"`
	Path              string `json:"path"`
	Line              int    `json:"line"`
	StartLine         int    `json:"startLine"`
	PullRequestReview struct {
		ID string `json:"id"`
	} `json:"pullRequestReview"`
}

type gqlIssueComment struct {
	ID     string `json:"id"`
	Author struct {
		Login string `json:"login"`
	} `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

// FetchPRData fetches all review data for a PR using the GraphQL API.
func FetchPRData(target *PRTarget) (*PRData, error) {
	client, err := api.DefaultGraphQLClient()
	if err != nil {
		return nil, fmt.Errorf("failed to create GraphQL client: %w\nMake sure you're authenticated with `gh auth login`", err)
	}

	data := &PRData{
		Owner:  target.Owner,
		Repo:   target.Repo,
		Number: target.Number,
	}

	var allReviews []gqlReview
	var allThreads []gqlReviewThread
	var allComments []gqlIssueComment

	// We paginate each top-level connection independently.
	// Start by fetching the first page of everything.
	var reviewsCursor, threadsCursor, commentsCursor *string
	reviewsDone, threadsDone, commentsDone := false, false, false

	for !reviewsDone || !threadsDone || !commentsDone {
		variables := map[string]interface{}{
			"owner": target.Owner,
			"repo":  target.Repo,
			"pr":    target.Number,
		}

		if reviewsCursor != nil {
			variables["reviewsCursor"] = *reviewsCursor
		}
		if threadsCursor != nil {
			variables["threadsCursor"] = *threadsCursor
		}
		if commentsCursor != nil {
			variables["commentsCursor"] = *commentsCursor
		}

		var resp graphqlResponse
		err := client.Do(graphqlQuery, variables, &resp)
		if err != nil {
			return nil, fmt.Errorf("GraphQL query failed: %w", err)
		}

		pr := resp.Repository.PullRequest

		if data.Title == "" {
			data.Title = pr.Title
		}

		// Collect reviews
		if !reviewsDone {
			allReviews = append(allReviews, pr.Reviews.Nodes...)
			if pr.Reviews.PageInfo.HasNextPage {
				cursor := pr.Reviews.PageInfo.EndCursor
				reviewsCursor = &cursor
			} else {
				reviewsDone = true
			}
		}

		// Collect threads
		if !threadsDone {
			allThreads = append(allThreads, pr.ReviewThreads.Nodes...)
			if pr.ReviewThreads.PageInfo.HasNextPage {
				cursor := pr.ReviewThreads.PageInfo.EndCursor
				threadsCursor = &cursor
			} else {
				threadsDone = true
			}
		}

		// Collect comments
		if !commentsDone {
			allComments = append(allComments, pr.Comments.Nodes...)
			if pr.Comments.PageInfo.HasNextPage {
				cursor := pr.Comments.PageInfo.EndCursor
				commentsCursor = &cursor
			} else {
				commentsDone = true
			}
		}
	}

	// Convert to domain types
	data.Reviews = convertReviews(allReviews)
	data.Threads = convertThreads(allThreads)
	data.IssueComments = convertIssueComments(allComments)

	return data, nil
}

func convertReviews(gqlReviews []gqlReview) []Review {
	reviews := make([]Review, 0, len(gqlReviews))
	for _, r := range gqlReviews {
		t, _ := time.Parse(time.RFC3339, r.SubmittedAt)
		reviews = append(reviews, Review{
			ID:          r.ID,
			User:        r.Author.Login,
			State:       r.State,
			Body:        r.Body,
			SubmittedAt: t,
			CommitID:    r.Commit.OID,
		})
	}
	return reviews
}

func convertThreads(gqlThreads []gqlReviewThread) []ReviewThread {
	threads := make([]ReviewThread, 0, len(gqlThreads))
	for _, t := range gqlThreads {
		resolvedBy := ""
		if t.ResolvedBy != nil {
			resolvedBy = t.ResolvedBy.Login
		}

		comments := make([]ReviewComment, 0, len(t.Comments.Nodes))
		for _, c := range t.Comments.Nodes {
			ct, _ := time.Parse(time.RFC3339, c.CreatedAt)
			comments = append(comments, ReviewComment{
				ID:        c.ID,
				User:      c.Author.Login,
				Body:      c.Body,
				Path:      c.Path,
				Line:      c.Line,
				StartLine: c.StartLine,
				CreatedAt: ct,
				Outdated:  c.Outdated,
				ReviewID:  c.PullRequestReview.ID,
			})
		}

		threads = append(threads, ReviewThread{
			ID:          t.ID,
			IsResolved:  t.IsResolved,
			IsOutdated:  t.IsOutdated,
			ResolvedBy:  resolvedBy,
			Path:        t.Path,
			Line:        t.Line,
			StartLine:   t.StartLine,
			DiffSide:    t.DiffSide,
			SubjectType: t.SubjectType,
			Comments:    comments,
		})
	}
	return threads
}

func convertIssueComments(gqlComments []gqlIssueComment) []IssueComment {
	comments := make([]IssueComment, 0, len(gqlComments))
	for _, c := range gqlComments {
		t, _ := time.Parse(time.RFC3339, c.CreatedAt)
		comments = append(comments, IssueComment{
			ID:        c.ID,
			User:      c.Author.Login,
			Body:      c.Body,
			CreatedAt: t,
		})
	}
	return comments
}

// RequestReviewers adds reviewers to a PR via the REST API.
func RequestReviewers(target *PRTarget, reviewers []string) error {
	client, err := api.DefaultRESTClient()
	if err != nil {
		return fmt.Errorf("failed to create REST client: %w\nMake sure you're authenticated with `gh auth login`", err)
	}

	path := fmt.Sprintf("repos/%s/%s/pulls/%d/requested_reviewers", target.Owner, target.Repo, target.Number)
	body := map[string]interface{}{
		"reviewers": reviewers,
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to encode request body: %w", err)
	}

	err = client.Post(path, bytes.NewReader(jsonBody), nil)
	if err != nil {
		return fmt.Errorf("failed to request reviewers: %w", err)
	}

	return nil
}
