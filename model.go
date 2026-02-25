package main

import (
	"sort"
	"time"
)

// Review represents a single PR review submission.
type Review struct {
	ID          string
	User        string
	State       string // APPROVED, CHANGES_REQUESTED, COMMENTED, DISMISSED, PENDING
	Body        string
	SubmittedAt time.Time
	CommitID    string
	Threads     []ReviewThread // inline comment threads belonging to this review
}

// ReviewThread represents a review conversation thread on a specific code location.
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

// ReviewComment represents a single comment within a review thread.
type ReviewComment struct {
	ID        string
	User      string
	Body      string
	Path      string
	Line      int
	StartLine int
	CreatedAt time.Time
	Outdated  bool
	ReviewID  string // links comment to parent review
}

// IssueComment represents a conversation-level (non-review) comment on the PR.
type IssueComment struct {
	ID        string
	User      string
	Body      string
	CreatedAt time.Time
}

// ReviewerSummary holds aggregated info about a reviewer for --reviewers mode.
type ReviewerSummary struct {
	Login       string
	ReviewCount int
	LatestState string
	LatestDate  time.Time
}

// ReviewerGroup holds all reviews for a single reviewer, ordered chronologically.
type ReviewerGroup struct {
	Login   string
	Reviews []Review
}

// PRData holds all fetched data for a pull request.
type PRData struct {
	Owner         string
	Repo          string
	Number        int
	Title         string
	Reviews       []Review
	Threads       []ReviewThread
	IssueComments []IssueComment
}

// GroupByReviewer groups reviews by reviewer login and sorts each group chronologically.
// It also filters by reviewer and --last N if specified.
func GroupByReviewer(reviews []Review, filterReviewer string, lastN int) []ReviewerGroup {
	grouped := make(map[string][]Review)
	var order []string

	for _, r := range reviews {
		if _, exists := grouped[r.User]; !exists {
			order = append(order, r.User)
		}
		grouped[r.User] = append(grouped[r.User], r)
	}

	// Sort each group chronologically
	for user := range grouped {
		sort.Slice(grouped[user], func(i, j int) bool {
			return grouped[user][i].SubmittedAt.Before(grouped[user][j].SubmittedAt)
		})
	}

	var result []ReviewerGroup
	for _, login := range order {
		if filterReviewer != "" && login != filterReviewer {
			continue
		}
		revs := grouped[login]
		if lastN > 0 && len(revs) > lastN {
			revs = revs[len(revs)-lastN:]
		}
		result = append(result, ReviewerGroup{
			Login:   login,
			Reviews: revs,
		})
	}

	return result
}

// AssociateThreads assigns review threads to their parent reviews based on the
// first comment's ReviewID. Threads that don't match any review are attached
// to a synthetic empty review.
func AssociateThreads(data *PRData, includeResolved bool) {
	reviewMap := make(map[string]*Review)
	for i := range data.Reviews {
		reviewMap[data.Reviews[i].ID] = &data.Reviews[i]
	}

	for _, thread := range data.Threads {
		if !includeResolved && thread.IsResolved {
			continue
		}
		if len(thread.Comments) == 0 {
			continue
		}

		// Thread belongs to the review of its first comment
		reviewID := thread.Comments[0].ReviewID
		if rev, ok := reviewMap[reviewID]; ok {
			rev.Threads = append(rev.Threads, thread)
		}
		// If no matching review found, the thread is orphaned -- skip it.
		// This can happen with pending reviews or deleted reviews.
	}
}

// BuildReviewerSummaries creates a summary for each reviewer.
func BuildReviewerSummaries(reviews []Review) []ReviewerSummary {
	summaries := make(map[string]*ReviewerSummary)
	var order []string

	for _, r := range reviews {
		s, exists := summaries[r.User]
		if !exists {
			s = &ReviewerSummary{Login: r.User}
			summaries[r.User] = s
			order = append(order, r.User)
		}
		s.ReviewCount++
		if r.SubmittedAt.After(s.LatestDate) {
			s.LatestDate = r.SubmittedAt
			s.LatestState = r.State
		}
	}

	var result []ReviewerSummary
	for _, login := range order {
		result = append(result, *summaries[login])
	}

	// Sort by latest date descending
	sort.Slice(result, func(i, j int) bool {
		return result[i].LatestDate.After(result[j].LatestDate)
	})

	return result
}
