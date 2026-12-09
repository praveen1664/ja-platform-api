// Package main is a developer script that fetches one project from the JAS API.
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
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/handler"
	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
)

// Bounds on the API calls this script makes.
const apiRequestTimeout = 30 * time.Second

func main() {
	// Configure pretty logging
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	zerolog.SetGlobalLevel(zerolog.InfoLevel)

	// Parse command-line flags
	apiURL := flag.String("api", "http://localhost:8080", "API base URL")
	group := flag.String("group", "", "Filter by business group (optional)")
	configurationID := flag.String("id", "", "Get specific K8s configuration by ID in format 'group-name' (optional)")
	jsonOutput := flag.Bool("json", false, "Output as JSON")
	verbose := flag.Bool("v", false, "Verbose output (debug mode)")
	flag.Parse()

	if *verbose {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	}

	// Build API URL
	var endpoint string
	if *configurationID != "" {
		// Get specific K8s configuration: GET /api/v1/k8s/configurations/{id}
		endpoint = fmt.Sprintf("%s/api/v1/k8s/configurations/%s", *apiURL, url.PathEscape(*configurationID))
	} else {
		// List K8s configurations: GET /api/v1/k8s/configurations or GET /api/v1/k8s/configurations?group=xxx
		endpoint = *apiURL + "/api/v1/k8s/configurations"
		if *group != "" {
			endpoint += "?group=" + url.QueryEscape(*group)
		}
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
		log.Fatal().Err(err).Msg("Failed to read response body")
		return
	}

	// If JSON output requested, print raw response and exit
	if *jsonOutput {
		fmt.Println(string(body))
		return
	}

	// Parse and format response for human-readable output
	if *configurationID != "" {
		// Single K8s configuration response (wrapped in data field)
		var apiResp types.APIResponse
		if err := json.Unmarshal(body, &apiResp); err != nil {
			log.Fatal().Err(err).Msg("Failed to parse response")
			return
		}
		// Re-encode and decode the data field to K8sConfiguration
		dataBytes, _ := json.Marshal(apiResp.Data)
		var configuration domain.K8sConfiguration
		if err := json.Unmarshal(dataBytes, &configuration); err != nil {
			log.Fatal().Err(err).Msg("Failed to parse K8s configuration data")
			return
		}
		printK8sConfigurationDetails(configuration)
	} else {
		// List K8s configurations response (wrapped in data field)
		var apiResp types.APIResponse
		if err := json.Unmarshal(body, &apiResp); err != nil {
			log.Fatal().Err(err).Msg("Failed to parse response")
			return
		}
		// Re-encode and decode the data field to ListK8sConfigurationsResponse
		dataBytes, _ := json.Marshal(apiResp.Data)
		var response handler.ListK8sConfigurationsResponse
		if err := json.Unmarshal(dataBytes, &response); err != nil {
			log.Fatal().Err(err).Msg("Failed to parse K8s configurations list data")
			return
		}
		printK8sConfigurationsList(response, *group)
	}
}

func printK8sConfigurationsList(response handler.ListK8sConfigurationsResponse, group string) {
	fmt.Printf("\n=== K8s Configurations ===\n")
	if group != "" {
		fmt.Printf("Group: %s\n", group)
	}
	fmt.Printf("\n")

	if len(response.Configurations) == 0 {
		fmt.Println("No K8s configurations found.")
		return
	}

	fmt.Printf("Found %d K8s configuration(s):\n\n", response.Total)

	for i, configuration := range response.Configurations {
		fmt.Printf("%d. %s (ID: %s)\n", i+1, configuration.Name, configuration.ID)
		fmt.Printf("   Group: %s\n", configuration.Group)
		fmt.Printf("   Apps:  %d\n", len(configuration.Apps))
		if len(configuration.Apps) > 0 {
			for _, app := range configuration.Apps {
				fmt.Printf("     - %s (cluster: %s, provider: %s)\n",
					app.Name, app.Cluster, app.Provider)
			}
		}
		fmt.Println()
	}
}

func printK8sConfigurationDetails(configuration domain.K8sConfiguration) {
	fmt.Printf("\n=== K8s Configuration: %s ===\n", configuration.Name)
	fmt.Printf("ID:    %s\n", configuration.ID)
	fmt.Printf("Group: %s\n\n", configuration.Group)

	if len(configuration.Apps) == 0 {
		fmt.Println("No applications found.")
		return
	}

	fmt.Printf("Applications (%d):\n\n", len(configuration.Apps))
	for i, app := range configuration.Apps {
		fmt.Printf("%d. %s\n", i+1, app.Name)
		fmt.Printf("   Cluster:  %s\n", app.Cluster)
		fmt.Printf("   Provider: %s\n", app.Provider)
		fmt.Println()
	}
}
