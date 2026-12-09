// Package main is a developer script that lists pull requests by label through the
// JAS API.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
)

// Bounds on the API calls this script makes.
const apiRequestTimeout = 30 * time.Second

// APIResponse wraps the data field from API responses.
type APIResponse[T any] struct {
	Data T `json:"data"`
}

// arrayFlags allows repeated flag values.
type arrayFlags []string

func (i *arrayFlags) String() string {
	return strings.Join(*i, ",")
}

func (i *arrayFlags) Set(value string) error {
	*i = append(*i, value)
	return nil
}

func main() {
	// Configure pretty logging
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	// Parse command-line flags
	var labels arrayFlags
	apiURL := flag.String("api", "http://localhost:8080", "API base URL")
	owner := flag.String("owner", "", "Repository owner (optional, defaults to GitOps repo)")
	repo := flag.String("repo", "", "Repository name (optional, defaults to GitOps repo)")
	state := flag.String("state", "open", "Filter by state: open, closed, all")
	flag.Var(&labels, "label", "Filter by label (can be specified multiple times, e.g., --label group:ja --label app:echo)")
	jsonOutput := flag.Bool("json", false, "Output as JSON")
	verbose := flag.Bool("v", false, "Verbose output (debug mode)")
	prNumber := flag.Int("number", 0, "Get specific PR by number (optional)")
	flag.Parse()

	if *verbose {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}

	// Build API URL
	var endpoint string
	params := url.Values{}

	if *prNumber > 0 {
		// Get specific PR: GET /api/v1/pull-requests/{number}
		endpoint = fmt.Sprintf("%s/api/v1/pull-requests/%d", *apiURL, *prNumber)
		if *owner != "" {
			params.Add("owner", *owner)
		}
		if *repo != "" {
			params.Add("repo", *repo)
		}
	} else {
		// List PRs: GET /api/v1/pull-requests with query parameters
		endpoint = *apiURL + "/api/v1/pull-requests"
		if *owner != "" {
			params.Add("owner", *owner)
		}
		if *repo != "" {
			params.Add("repo", *repo)
		}
		if *state != "" {
			params.Add("state", *state)
		}

		// Always filter by created_by:ja-platform-api
		allLabels := []string{"created_by:ja-platform-api"}
		allLabels = append(allLabels, labels...)

		// Parse labels and add as query parameters
		for _, label := range allLabels {
			// Check if label contains a colon (key:value format)
			parts := strings.SplitN(label, ":", 2)
			if len(parts) == 2 {
				params.Add(parts[0], parts[1])
			} else {
				log.Warn().Str("label", label).Msg("Label format should be key:value, skipping")
			}
		}
	}

	if len(params) > 0 {
		endpoint += "?" + params.Encode()
	}

	log.Debug().Str("url", endpoint).Msg("Making API request")

	// Make HTTP request
	// A bounded client with a request context: http.Get has no timeout at all, so a
	// hung API leaves this script waiting forever with no way to interrupt it.
	ctx, cancel := context.WithTimeout(context.Background(), apiRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to build API request")
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to make API request")
		return
	}
	defer func() { _ = resp.Body.Close() }()

	// Check status code
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		log.Fatal().
			Int("status", resp.StatusCode).
			Str("body", string(body)).
			Msg("API request failed")
		return
	}

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to read response")
		return
	}

	// Parse response (wrapped in data field)
	if *prNumber > 0 {
		// Single PR response
		var apiResp APIResponse[types.PullRequestStatus]
		if err := json.Unmarshal(body, &apiResp); err != nil {
			log.Fatal().Err(err).Msg("Failed to parse response")
			return
		}

		if *jsonOutput {
			printJSON(apiResp.Data)
		} else {
			printPRDetails(apiResp.Data)
		}
	} else {
		// List of PRs response
		var apiResp APIResponse[[]types.PullRequestStatus]
		if err := json.Unmarshal(body, &apiResp); err != nil {
			log.Fatal().Err(err).Msg("Failed to parse response")
			return
		}

		if *jsonOutput {
			printJSON(apiResp.Data)
		} else {
			printPRList(apiResp.Data)
		}
	}
}

func printJSON(data interface{}) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(data); err != nil {
		log.Fatal().Err(err).Msg("Failed to encode JSON")
		return
	}
}

func printPRList(prs []types.PullRequestStatus) {
	if len(prs) == 0 {
		fmt.Println("No pull requests found matching the criteria.")
		return
	}

	fmt.Printf("\n📋 Found %d Pull Request(s):\n\n", len(prs))

	for i, pr := range prs {
		fmt.Printf("─────────────────────────────────────────────────────────────────\n")
		fmt.Printf("PR #%d: %s\n", pr.Number, pr.Title)
		fmt.Printf("  Repository: %s/%s\n", pr.Owner, pr.Repo)
		fmt.Printf("  URL: %s\n", pr.URL)
		fmt.Printf("  State: %s", pr.State)
		if pr.Draft {
			fmt.Printf(" (DRAFT)")
		}
		fmt.Printf("\n")
		fmt.Printf("  Branch: %s\n", pr.Branch)
		fmt.Printf("  Author: %s\n", pr.Author)
		fmt.Printf("  Updated: %s\n", pr.UpdatedAt.Format("2006-01-02 15:04:05"))

		// Checks status
		statusSymbol := getStatusSymbol(pr.OverallCheckStatus)
		fmt.Printf("  Checks: %s %s\n", statusSymbol, pr.OverallCheckStatus)

		// Mergeable status
		if pr.MergeableState != "" {
			fmt.Printf("  Mergeable: %s\n", pr.MergeableState)
		}

		// Required checks state
		if pr.RequiredChecksState != "" {
			fmt.Printf("  Required Checks: %s\n", pr.RequiredChecksState)
		}

		// Needs assistance
		if pr.NeedsAssistance {
			fmt.Printf("  ⚠️  Needs Assistance\n")
		}

		// Labels
		if len(pr.Labels) > 0 {
			fmt.Printf("  Labels: %s\n", strings.Join(pr.Labels, ", "))
		}

		// Reviewers
		if len(pr.Reviewers) > 0 {
			fmt.Printf("  Reviewers: %s\n", strings.Join(pr.Reviewers, ", "))
		}

		if i < len(prs)-1 {
			fmt.Println()
		}
	}

	fmt.Printf("─────────────────────────────────────────────────────────────────\n")
}

func printPRDetails(pr types.PullRequestStatus) {
	fmt.Println("\n📋 Pull Request Details:")
	fmt.Printf("\n═══════════════════════════════════════════════════════════════════\n")
	fmt.Printf("PR #%d: %s\n", pr.Number, pr.Title)
	fmt.Printf("═══════════════════════════════════════════════════════════════════\n\n")

	fmt.Printf("🔗 Repository: %s/%s\n", pr.Owner, pr.Repo)
	fmt.Printf("🔗 URL: %s\n\n", pr.URL)

	fmt.Printf("📊 Status:\n")
	fmt.Printf("   State: %s", pr.State)
	if pr.Draft {
		fmt.Printf(" (DRAFT)")
	}
	fmt.Printf("\n")
	statusSymbol := getStatusSymbol(pr.OverallCheckStatus)
	fmt.Printf("   Checks: %s %s\n", statusSymbol, pr.OverallCheckStatus)
	if pr.MergeableState != "" {
		fmt.Printf("   Mergeable: %s\n", pr.MergeableState)
	}
	if pr.RequiredChecksState != "" {
		fmt.Printf("   Required Checks: %s\n", pr.RequiredChecksState)
	}
	if pr.NeedsAssistance {
		fmt.Printf("   ⚠️  Needs Assistance\n")
	}
	fmt.Println()

	fmt.Printf("🌿 Branch: %s\n\n", pr.Branch)

	fmt.Printf("👤 Author: %s\n\n", pr.Author)

	if len(pr.Reviewers) > 0 {
		fmt.Printf("👥 Reviewers:\n")
		for _, reviewer := range pr.Reviewers {
			fmt.Printf("   • %s\n", reviewer)
		}
		fmt.Println()
	}

	fmt.Printf("🕐 Updated: %s\n\n", pr.UpdatedAt.Format("2006-01-02 15:04:05"))

	if len(pr.Labels) > 0 {
		fmt.Printf("🏷️  Labels:\n")
		for _, label := range pr.Labels {
			fmt.Printf("   • %s\n", label)
		}
		fmt.Println()
	}

	if len(pr.Checks) > 0 {
		fmt.Printf("✅ Checks (%d):\n", len(pr.Checks))
		for _, check := range pr.Checks {
			symbol := getCheckSymbol(check.Status, check.Conclusion)
			fmt.Printf("   %s %s", symbol, check.Name)
			if check.Conclusion != "" {
				fmt.Printf(" [%s]", check.Conclusion)
			}
			fmt.Printf("\n")
		}
		fmt.Println()
	}

	fmt.Printf("═══════════════════════════════════════════════════════════════════\n")
}

func getStatusSymbol(status string) string {
	switch strings.ToLower(status) {
	case "success":
		return "✅"
	case "pending", "in_progress":
		return "🔄"
	case "failure", "failed":
		return "❌"
	case "unknown", "":
		return "❓"
	default:
		return "•"
	}
}

func getCheckSymbol(status, conclusion string) string {
	if conclusion != "" {
		switch strings.ToLower(conclusion) {
		case "success":
			return "✅"
		case "failure":
			return "❌"
		case "cancelled":
			return "🚫"
		case "skipped":
			return "⏭️"
		default:
			return "•"
		}
	}
	switch strings.ToLower(status) {
	case "completed":
		return "✅"
	case "in_progress", "queued":
		return "🔄"
	default:
		return "•"
	}
}
