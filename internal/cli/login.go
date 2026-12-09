package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

// Fixed loopback port for the OAuth callback, so it can be whitelisted as a redirect URI.
const callbackPort = 8457

// NewLoginCmd builds the "jas login" command.
func NewLoginCmd() *cobra.Command {
	var (
		accessToken string
		idToken     string
	)

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate with the JAS API",
		Long: `Authenticate with the JAS API via browser sign-in or manual token paste.

Browser login (default — opens the identity provider via the API):
  jas login

Manual token paste:
  jas login --access-token eyJ... --id-token eyJ...`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			hostname, _ := cmd.Flags().GetString("hostname")
			scheme, _ := cmd.Flags().GetString("scheme")

			// Manual token mode
			if accessToken != "" && idToken != "" {
				cfg := &auth.TokenConfig{
					AccessToken: accessToken,
					IDToken:     idToken,
				}
				if err := auth.SaveTokenConfig(cfg); err != nil {
					return fmt.Errorf("saving tokens: %w", err)
				}
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Tokens saved to", auth.ConfigPath())
				RefreshSchemasOnLogin(hostname, scheme)
				return nil
			}

			if accessToken != "" || idToken != "" {
				return errors.New("both --access-token and --id-token must be provided together")
			}

			apiBase := ResolveScheme(scheme, hostname) + "://" + hostname
			if err := DoAPILogin(apiBase); err != nil {
				return err
			}
			RefreshSchemasOnLogin(hostname, scheme)
			return nil
		},
	}

	cmd.Flags().StringVar(&accessToken, "access-token", "", "Access token (manual mode)")
	cmd.Flags().StringVar(&idToken, "id-token", "", "ID token (manual mode)")

	return cmd
}

// NewLogoutCmd builds the "jas logout" command.
func NewLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Remove saved authentication tokens",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := auth.DeleteTokenConfig(); err != nil {
				return fmt.Errorf("removing tokens: %w", err)
			}
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "Logged out. Tokens removed.")
			return nil
		},
	}
}

// RefreshSchemasOnLogin fetches and caches schemas from the API after login.
// Best-effort: failure is logged but does not block login.
func RefreshSchemasOnLogin(hostname, scheme string) {
	h := hostname
	if envHost := os.Getenv("JAS_HOSTNAME"); envHost != "" {
		h = envHost
	}
	apiBase := ResolveScheme(scheme, h) + "://" + h
	result, err := FetchRemoteSchemas(apiBase)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to refresh schema cache: %v\n", err)
		return
	}
	if err := SaveSchemasToCache(result); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Warning: failed to write schema cache: %v\n", err)
		return
	}

	// Count schemas with CLI paths
	count := 0
	for _, raw := range result.Schemas {
		var peek struct {
			CLI struct {
				Path string `json:"path"`
			} `json:"cli"`
		}
		if json.Unmarshal(raw, &peek) == nil && peek.CLI.Path != "" {
			count++
		}
	}
	_, _ = fmt.Fprintf(os.Stderr, "Schema cache refreshed. %d commands available.\n", count)
}

// DoAPILogin performs browser-based OAuth login via the API.
func DoAPILogin(apiBase string) error {
	_, err := auth.DoLogin(apiBase,
		auth.WithPort(callbackPort),
		auth.WithLogger(func(format string, args ...any) {
			_, _ = fmt.Fprintf(os.Stderr, format+"\n", args...)
		}),
	)
	return err
}
