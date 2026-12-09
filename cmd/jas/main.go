// Package main implements the jas CLI. Its command tree is generated at runtime from
// the schema the API serves, so new commands need no change here.
package main

import (
	"fmt"
	"os"

	"github.com/justadvancetechnology/ja-platform-api/internal/cli"
)

var version = "dev"

func main() {
	if err := cli.New(version).Execute(); err != nil {
		if !cli.IsSilentError(err) {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		os.Exit(1)
	}
}
