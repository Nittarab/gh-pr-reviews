package main

import (
	"fmt"
	"io"
	"strings"
)

// FormatMarkdown writes LLM-optimized compact markdown to the writer.
func FormatMarkdown(w io.Writer, data *PRData, groups []ReviewerGroup, includeComments bool) {
	fmt.Fprintf(w, "# PR #%d: %s (%s/%s)\n", data.Number, data.Title, data.Owner, data.Repo)

	for _, group := range groups {
		fmt.Fprintln(w)
		for _, review := range group.Reviews {
			fmt.Fprintf(w, "## @%s [%s] %s\n", review.User, review.State, review.SubmittedAt.Format("2006-01-02"))
			if body := strings.TrimSpace(review.Body); body != "" {
				fmt.Fprintf(w, "%s\n", body)
			}
			formatThreads(w, review.Threads)
			fmt.Fprintln(w)
		}
	}

	if includeComments && len(data.IssueComments) > 0 {
		fmt.Fprintln(w, "## Conversation")
		for _, c := range data.IssueComments {
			body := strings.TrimSpace(c.Body)
			// Collapse multi-line bodies to keep it compact
			fmt.Fprintf(w, "@%s (%s): %s\n", c.User, c.CreatedAt.Format("2006-01-02"), body)
		}
	}
}

// formatThreads writes inline comment threads as a compact dash list.
func formatThreads(w io.Writer, threads []ReviewThread) {
	if len(threads) == 0 {
		return
	}
	fmt.Fprintln(w)
	for _, thread := range threads {
		loc := formatLocation(thread.Path, thread.Line, thread.StartLine)
		suffix := ""
		if thread.IsResolved {
			if thread.ResolvedBy != "" {
				suffix = fmt.Sprintf(" [RESOLVED by @%s]", thread.ResolvedBy)
			} else {
				suffix = " [RESOLVED]"
			}
		}

		// First comment is the thread starter
		if len(thread.Comments) > 0 {
			body := compactBody(thread.Comments[0].Body)
			fmt.Fprintf(w, "- %s%s — %s\n", loc, suffix, body)

			// Subsequent comments are replies
			for _, reply := range thread.Comments[1:] {
				replyBody := compactBody(reply.Body)
				fmt.Fprintf(w, "  - @%s: %s\n", reply.User, replyBody)
			}
		}
	}
}

// formatLocation formats file:line or file:startLine-endLine.
func formatLocation(path string, line, startLine int) string {
	if startLine > 0 && startLine != line {
		return fmt.Sprintf("%s:%d-%d", path, startLine, line)
	}
	if line > 0 {
		return fmt.Sprintf("%s:%d", path, line)
	}
	return path
}

// compactBody trims whitespace and collapses to a single line if short enough.
func compactBody(body string) string {
	body = strings.TrimSpace(body)
	// Keep multi-line bodies as-is if they contain meaningful structure
	// (code blocks, lists, etc.)
	if strings.Contains(body, "```") || strings.Contains(body, "\n- ") || strings.Contains(body, "\n* ") {
		return body
	}
	// For simple multi-line text, collapse to single line
	lines := strings.Split(body, "\n")
	if len(lines) <= 3 {
		var parts []string
		for _, l := range lines {
			l = strings.TrimSpace(l)
			if l != "" {
				parts = append(parts, l)
			}
		}
		return strings.Join(parts, " ")
	}
	return body
}

// FormatReviewersList writes the --reviewers summary table.
func FormatReviewersList(w io.Writer, data *PRData, summaries []ReviewerSummary) {
	fmt.Fprintf(w, "Reviewers for %s/%s #%d:\n\n", data.Owner, data.Repo, data.Number)
	fmt.Fprintf(w, "%-20s %-8s %-20s %s\n", "REVIEWER", "REVIEWS", "LATEST STATE", "LATEST DATE")
	for _, s := range summaries {
		fmt.Fprintf(w, "%-20s %-8d %-20s %s\n",
			"@"+s.Login,
			s.ReviewCount,
			s.LatestState,
			s.LatestDate.Format("2006-01-02"),
		)
	}
}
