package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	// Define flags
	reviewer := flag.String("reviewer", "", "Show only reviews/comments from this reviewer")
	last := flag.Int("last", 0, "Show only the N most recent reviews per reviewer")
	reviewers := flag.Bool("reviewers", false, "List mode: print reviewers summary table and exit")
	noComments := flag.Bool("no-comments", false, "Suppress conversation-level comments")
	resolved := flag.Bool("resolved", false, "Include resolved threads (hidden by default)")
	requestReview := flag.String("request-review", "", "Request review from users (comma-separated logins)")

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: gh pr-reviews [flags] [owner/repo] [pr_number]\n\n")
		fmt.Fprintf(os.Stderr, "Fetch and display PR reviews, inline comments, and conversation comments.\n\n")
		fmt.Fprintf(os.Stderr, "Flags:\n")
		flag.PrintDefaults()
	}

	flag.Parse()
	args := flag.Args()

	// Resolve target PR
	target, err := ResolvePR(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// --request-review mode: add reviewers and exit
	if *requestReview != "" {
		logins := strings.Split(*requestReview, ",")
		for i := range logins {
			logins[i] = strings.TrimSpace(logins[i])
		}
		if err := RequestReviewers(target, logins); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stdout, "Requested review from %s on %s/%s #%d\n", strings.Join(logins, ", "), target.Owner, target.Repo, target.Number)
		return
	}

	// Fetch data from GitHub API
	data, err := FetchPRData(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	// --reviewers list mode
	if *reviewers {
		summaries := BuildReviewerSummaries(data.Reviews)
		FormatReviewersList(os.Stdout, data, summaries)
		return
	}

	// Associate threads with reviews
	AssociateThreads(data, *resolved)

	// Group and filter
	groups := GroupByReviewer(data.Reviews, *reviewer, *last)

	// Render output
	FormatMarkdown(os.Stdout, data, groups, !*noComments)
}
