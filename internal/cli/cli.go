// Package cli builds the jas command tree from the schema envelope the API serves,
// caching it locally with stale-while-revalidate.
package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// New builds the complete jas CLI command tree.
func New(version string) *cobra.Command {
	root := &cobra.Command{
		Use:           "jas",
		Short:         "Just Advance Hosting Services CLI",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	var hostname, scheme, token, idToken, output string
	var admin bool
	var assumeRole string

	defaultHostname := "ja-hosting-api.aws.prod-justadvancetechnology.xyz"
	if env := os.Getenv("JAS_HOSTNAME"); env != "" {
		defaultHostname = env
	}
	root.PersistentFlags().StringVar(&hostname, "hostname", defaultHostname, "API hostname (env: JAS_HOSTNAME)")
	root.PersistentFlags().StringVar(&scheme, "scheme", "", "http or https (auto-detected from hostname if omitted)")
	root.PersistentFlags().StringVar(&token, "token", "", "Bearer token for authentication")
	root.PersistentFlags().StringVar(&idToken, "id-token", "", "ID token for authentication (X-ID-Token header)")
	root.PersistentFlags().StringVar(&output, "output", "table", "Output format: table, json (default: table)")

	defaultAdmin := os.Getenv("JAS_ADMIN") == "true"
	root.PersistentFlags().BoolVar(&admin, "admin", defaultAdmin, "Enable admin mode (env: JAS_ADMIN)")
	root.PersistentFlags().StringVar(&assumeRole, "as-role", os.Getenv("JAS_ASSUME_ROLE"), "Assume a role (env: JAS_ASSUME_ROLE)")

	root.AddCommand(NewLoginCmd())
	root.AddCommand(NewLogoutCmd())
	root.AddCommand(NewRefreshCmd())

	// Load schema envelope from cache (stale-while-revalidate)
	envelope := LoadSchemas(hostname, scheme)

	// Track whether API commands were loaded (for root help message)
	apiCommandsLoaded := false

	if envelope != nil {
		// Check schema version compatibility — silently skip API commands on mismatch
		if err, warned := CheckSchemaVersion(envelope.SchemaVersion, MaxSchemaVersion); err != nil {
			// Major version mismatch — don't register API commands, don't print anything.
			// The warning only shows if the user runs `jas` with no subcommand (see below).
		} else {
			if warned {
				fmt.Fprintf(os.Stderr, "Warning: API schema %s is newer than this CLI understands (%s). Some features may not appear. Consider: brew upgrade jas\n",
					envelope.SchemaVersion, MaxSchemaVersion)
			}

			apiCommandsLoaded = true
			groups := map[string]*cobra.Command{}

			for _, data := range envelope.Schemas {
				var s APISchema
				if err := json.Unmarshal(data, &s); err != nil {
					fmt.Fprintf(os.Stderr, "Warning: skipping unparseable schema: %v\n", err)
					continue
				}

				if s.CLI.Path == "" {
					continue
				}

				parts := strings.Split(s.CLI.Path, " ")
				leaf := parts[len(parts)-1]

				parent := root
				for i := range len(parts) - 1 {
					key := strings.Join(parts[:i+1], " ")
					if cmd, ok := groups[key]; ok {
						parent = cmd
					} else {
						desc := parts[i] + " operations"
						if g, ok := envelope.Groups[parts[i]]; ok {
							desc = g.Description
						}
						cmd := &cobra.Command{
							Use:   parts[i],
							Short: desc,
							RunE: func(cmd *cobra.Command, args []string) error {
								if len(args) > 0 {
									return fmt.Errorf("unknown command %q for %q\nRun '%s --help' for usage", args[0], cmd.CommandPath(), cmd.CommandPath())
								}
								_ = cmd.Help()
								return fmt.Errorf("a subcommand is required\nRun '%s --help' for usage", cmd.CommandPath())
							},
						}
						parent.AddCommand(cmd)
						groups[key] = cmd
						parent = cmd
					}
				}

				cmd := BuildCommand(leaf, s, &hostname, &scheme, &token, &idToken, &admin, &assumeRole, envelope.Completions)
				parent.AddCommand(cmd)
			}
		}
	}

	// If API commands weren't loaded, show a message only when running `jas` with no subcommand
	if !apiCommandsLoaded {
		root.Long = "Just Advance Hosting Services CLI\n\nNo API commands available (schema version mismatch or no cache).\nLocal commands (secrets, login, logout, refresh) remain available.\nRun 'jas login' or upgrade: brew upgrade jas"
	}

	return root
}
