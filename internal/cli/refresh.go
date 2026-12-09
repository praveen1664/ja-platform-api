package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// NewRefreshCmd builds the "jas refresh" command.
func NewRefreshCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "refresh",
		Short: "Refresh CLI commands from the API",
		Long:  "Fetches the latest command schemas from the JAS API and updates the local cache. New commands will be available immediately on the next run.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			hostname, _ := cmd.Flags().GetString("hostname")
			scheme, _ := cmd.Flags().GetString("scheme")

			apiBase := ResolveScheme(scheme, hostname) + "://" + hostname
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Fetching schemas from %s...\n", apiBase)

			envelope, err := FetchRemoteSchemas(apiBase)
			if err != nil {
				return fmt.Errorf("failed to fetch schemas: %w", err)
			}

			if err := SaveSchemasToCache(envelope); err != nil {
				return fmt.Errorf("failed to save schemas: %w", err)
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Refreshed %d commands (schema version %s)\n", len(envelope.Schemas), envelope.SchemaVersion)
			return nil
		},
	}
}
