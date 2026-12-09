// Package main is a developer script that reads and updates a single Kubernetes app
// configuration through the JAS API.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/justadvancetechnology/ja-platform-api/internal/http/types"
)

// Bounds on the API calls this script makes.
const (
	apiRequestTimeout = 30 * time.Second
	apiWriteTimeout   = 60 * time.Second
)

func main() {
	// Load .env file if it exists (from project root)
	if err := godotenv.Load("../../.env"); err != nil {
		log.Println("No .env file found (this is OK if using environment variables)")
	}

	// Define subcommands
	getCmd := flag.NewFlagSet("get", flag.ExitOnError)
	updateCmd := flag.NewFlagSet("update", flag.ExitOnError)

	// Common flags
	apiURL := getEnv("API_URL", "http://localhost:8080")
	cluster := getEnv("CLUSTER", "apps-dev-1")
	projectID := getEnv("PROJECT_ID", "ja-testing")
	appName := getEnv("APP_NAME", "echo")

	// Update-specific flags
	autoMerge := updateCmd.Bool("auto-merge", false, "Enable auto-merge when checks pass")

	// Check for subcommand
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "get":
		if err := getCmd.Parse(os.Args[2:]); err != nil {
			log.Fatalf("Failed to parse get command flags: %v", err)
			return
		}
		getConfig(apiURL, cluster, projectID, appName)
	case "update":
		if err := updateCmd.Parse(os.Args[2:]); err != nil {
			log.Fatalf("Failed to parse update command flags: %v", err)
			return
		}
		updateConfig(apiURL, cluster, projectID, appName, *autoMerge)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Printf("Unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("K8s App Configuration Tool")
	fmt.Println("\nUsage:")
	fmt.Println("  go run main.go <command> [options]")
	fmt.Println("\nCommands:")
	fmt.Println("  get       Get current k8s app configuration")
	fmt.Println("  update    Update k8s app configuration (creates a PR)")
	fmt.Println("  help      Show this help message")
	fmt.Println("\nEnvironment Variables:")
	fmt.Println("  API_URL    - API base URL (default: http://localhost:8080)")
	fmt.Println("  CLUSTER    - Cluster name (default: apps-dev-1)")
	fmt.Println("  PROJECT_ID - Project ID in format group-name (default: ja-testing)")
	fmt.Println("  APP_NAME   - Application name (default: echo)")
	fmt.Println("\nUpdate Command Flags:")
	fmt.Println("  -auto-merge        Enable auto-merge when checks pass")
	fmt.Println("\nExamples:")
	fmt.Println("  # Get configuration")
	fmt.Println("  go run main.go get")
	fmt.Println("  CLUSTER=apps-prod-1 go run main.go get")
	fmt.Println("\n  # Update configuration")
	fmt.Println("  go run main.go update")
	fmt.Println("  go run main.go update -auto-merge")
}

// APIResponse wraps the data field from API responses.
type APIResponse[T any] struct {
	Data T `json:"data"`
}

func getConfig(apiURL, cluster, projectID, appName string) {
	// Build the GET URL with query parameters
	getURL := fmt.Sprintf("%s/api/v1/k8s/apps?cluster=%s&project_id=%s&app=%s", apiURL, cluster, projectID, appName)

	fmt.Printf("🔍 Getting k8s app configuration...\n")
	fmt.Printf("Cluster: %s\n", cluster)
	fmt.Printf("Project ID: %s\n", projectID)
	fmt.Printf("App Name: %s\n\n", appName)
	fmt.Printf("GET %s\n\n", getURL)

	// Make the GET request
	// A bounded client with a request context: http.Get has no timeout at all, so a
	// hung API leaves this script waiting forever with no way to interrupt it.
	ctx, cancel := context.WithTimeout(context.Background(), apiRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, getURL, http.NoBody)
	if err != nil {
		log.Fatalf("Failed to build request: %v", err)
		return
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Fatalf("Failed to get configuration: %v", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatalf("Failed to read response: %v", err)
		return
	}

	fmt.Printf("Response Status: %s\n\n", resp.Status)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		fmt.Printf("❌ Failed to get configuration.\n")
		fmt.Printf("Response Body:\n%s\n", string(body))
		os.Exit(1)
	}

	// Parse the JSON response (wrapped in data field)
	var apiResp APIResponse[types.GetK8sAppResponse]
	if err := json.Unmarshal(body, &apiResp); err != nil {
		log.Fatalf("Failed to parse response: %v", err)
		return
	}
	response := apiResp.Data

	// Display metadata
	fmt.Printf("📦 Configuration Details:\n")
	fmt.Printf("   Provider: %s\n", response.Provider)
	fmt.Printf("   Cluster: %s\n", response.Cluster)
	fmt.Printf("   Group: %s\n", response.Group)
	fmt.Printf("   Project: %s\n", response.Project)
	fmt.Printf("   Project ID: %s\n", response.ProjectID)
	fmt.Printf("   App Name: %s\n", response.AppName)
	fmt.Printf("   Directory Path: %s\n", response.DirectoryPath)
	fmt.Printf("   App File Path: %s\n", response.AppFilePath)
	fmt.Printf("   File Count: %d\n\n", len(response.Files))

	// Display all files
	if len(response.Files) == 0 {
		fmt.Println("⚠️  No files found in directory")
	} else {
		for i, file := range response.Files {
			fmt.Printf("📄 File %d: %s\n", i+1, file.Path)
			fmt.Println("─────────────────────────────────────────────────────────────")
			fmt.Println(file.Content)
			fmt.Println("─────────────────────────────────────────────────────────────")
			if i < len(response.Files)-1 {
				fmt.Println() // Add spacing between files
			}
		}
	}

	fmt.Println("\n✅ Success! Configuration retrieved.")
}

func updateConfig(apiURL, cluster, projectID, appName string, autoMerge bool) {
	// Sample YAML content for first test file
	testFile1 := `# Test file 1 - Echo service configuration
replicaCount: 2

resources:
  limits:
    cpu: 100m
    memory: 128Mi
  requests:
    cpu: 50m
    memory: 64Mi
`

	// Sample YAML content for second test file
	testFile2 := `# Test file 2 - Additional configuration
environment: development
debug: true

features:
  - feature1
  - feature2
  - feature3

monitoring:
  enabled: true
  interval: 30s

logging:
  level: info
  format: json
`

	// Create the request with multiple files
	req := types.UpdateK8sAppRequest{
		Cluster:   cluster,
		ProjectID: projectID,
		AppName:   appName,
		Files: []types.K8sAppFileUpdate{
			{FilePath: "values.test1.yaml", Content: testFile1},
			{FilePath: "values.test2.yaml", Content: testFile2},
		},
		Title:       fmt.Sprintf("Update %s/%s/%s configuration (multi-file test)", cluster, projectID, appName),
		Description: "Automated test update with multiple files to demonstrate multi-file PR functionality",
		AutoMerge:   autoMerge,
		Labels:      []string{},
	}

	// Build the PUT URL with query parameters
	updateURL := fmt.Sprintf("%s/api/v1/k8s/apps?cluster=%s&project_id=%s&app=%s", apiURL, cluster, projectID, appName)

	// Display update summary
	fmt.Println("═══════════════════════════════════════════════════════════════════")
	fmt.Println("📝 Updating K8s App Configuration")
	fmt.Println("═══════════════════════════════════════════════════════════════════")
	fmt.Printf("\n📍 Target:\n")
	fmt.Printf("   Cluster:    %s\n", cluster)
	fmt.Printf("   Project ID: %s\n", projectID)
	fmt.Printf("   App Name:   %s\n", appName)
	fmt.Printf("\n📄 Files to Update (%d):\n", len(req.Files))
	for i, file := range req.Files {
		fmt.Printf("   %d. %s\n", i+1, file.FilePath)
	}
	fmt.Printf("\n📋 Pull Request:\n")
	fmt.Printf("   Title:      %s\n", req.Title)
	if req.Description != "" {
		fmt.Printf("   Description: %s\n", req.Description)
	}
	fmt.Printf("   Auto-merge: %v\n", autoMerge)
	if len(req.Labels) > 0 {
		fmt.Printf("   Labels:     %s\n", strings.Join(req.Labels, ", "))
	}
	fmt.Println()

	jsonData, err := json.MarshalIndent(req, "", "  ")
	if err != nil {
		log.Fatalf("Failed to marshal request: %v", err)
		return
	}

	putCtx, putCancel := context.WithTimeout(context.Background(), apiWriteTimeout)
	defer putCancel()
	httpReq, err := http.NewRequestWithContext(putCtx, http.MethodPut, updateURL, bytes.NewBuffer(jsonData))
	if err != nil {
		log.Fatalf("Failed to create request: %v", err)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")

	fmt.Printf("🔄 Sending request to: %s\n", updateURL)
	fmt.Println()

	client := &http.Client{}
	updateResp, err := client.Do(httpReq)
	if err != nil {
		log.Fatalf("Failed to send request: %v", err)
		return
	}
	defer func() { _ = updateResp.Body.Close() }()

	body, err := io.ReadAll(updateResp.Body)
	if err != nil {
		log.Fatalf("Failed to read response: %v", err)
		return
	}

	if updateResp.StatusCode < 200 || updateResp.StatusCode >= 300 {
		// Try to parse error response
		var errResp types.ErrorResponse
		if err := json.Unmarshal(body, &errResp); err == nil {
			fmt.Println("═══════════════════════════════════════════════════════════════════")
			fmt.Println("❌ Failed to Update Configuration")
			fmt.Println("═══════════════════════════════════════════════════════════════════")
			fmt.Printf("\nStatus: %s\n", updateResp.Status)
			fmt.Printf("Error:  %s\n", errResp.Error)
			if errResp.Message != "" {
				fmt.Printf("Details: %s\n", errResp.Message)
			}
			fmt.Println()
		} else {
			fmt.Println("═══════════════════════════════════════════════════════════════════")
			fmt.Println("❌ Failed to Update Configuration")
			fmt.Println("═══════════════════════════════════════════════════════════════════")
			fmt.Printf("\nStatus: %s\n", updateResp.Status)
			fmt.Printf("Response Body:\n%s\n", string(body))
			fmt.Println()
		}
		os.Exit(1)
	}

	// Parse the JSON response (wrapped in data field)
	var apiResp APIResponse[types.UpdateK8sAppResponse]
	if err := json.Unmarshal(body, &apiResp); err != nil {
		log.Fatalf("Failed to parse response: %v\nResponse body: %s", err, string(body))
		return
	}
	response := apiResp.Data

	// Display success message with PR details
	fmt.Println("═══════════════════════════════════════════════════════════════════")
	fmt.Println("✅ Success! Pull Request Created")
	fmt.Println("═══════════════════════════════════════════════════════════════════")
	fmt.Printf("\n🔗 Pull Request:\n")
	fmt.Printf("   Number: #%d\n", response.PRNumber)
	fmt.Printf("   URL:    %s\n", response.PRURL)
	fmt.Printf("\n🌿 Branch Information:\n")
	fmt.Printf("   Branch:     %s\n", response.BranchName)
	fmt.Printf("   Base:       %s\n", response.BaseBranch)
	fmt.Printf("\n📝 Files Updated (%d):\n", len(response.FilesUpdated))
	for i, file := range response.FilesUpdated {
		fmt.Printf("   %d. %s\n", i+1, file)
	}
	if autoMerge {
		fmt.Printf("\n🤖 Auto-merge: Enabled (PR will merge automatically when checks pass)\n")
	}
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════════════")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
