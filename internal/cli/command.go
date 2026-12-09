package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/justadvancetechnology/ja-platform-api/internal/auth"
)

// FlagName converts a snake_case parameter name to a kebab-case flag name.
func FlagName(param string) string {
	return strings.ReplaceAll(param, "_", "-")
}

// MarkRequired marks a flag as required and prepends "(required)" to its usage text.
func MarkRequired(cmd *cobra.Command, name string) {
	fn := FlagName(name)
	_ = cmd.MarkFlagRequired(fn)
	if f := cmd.Flags().Lookup(fn); f != nil {
		f.Usage = "(required) " + f.Usage
	}
}

// BuildCommand creates a Cobra leaf command from an APISchema.
// It registers flags, builds the HTTP request, handles auth retry, and formats output.
// envelopeCompletions provides shared completion directives keyed by snake_case parameter name;
// individual schema properties can still override with inline "completion" blocks.
func BuildCommand(use string, s APISchema, hostname, scheme, token, idToken *string, admin *bool, assumeRole *string, envelopeCompletions map[string]*CompletionDirective) *cobra.Command {
	cmd := &cobra.Command{
		Use:   use,
		Short: s.Title,
		Long:  s.Description,
	}

	// Track flag types for the handler
	paramTypes := map[string]string{}

	if s.Parameters != nil {
		if s.Parameters.Path != nil {
			RegisterGroupFlags(cmd, s.Parameters.Path, paramTypes, hostname, scheme, envelopeCompletions)
		}
		if s.Parameters.Query != nil {
			RegisterGroupFlags(cmd, s.Parameters.Query, paramTypes, hostname, scheme, envelopeCompletions)
		}
	}

	// For write operations, register --body and individual property flags
	isWrite := s.Method == http.MethodPost || s.Method == http.MethodPut
	var bodyProps map[string]Property
	if isWrite && len(s.Properties) > 0 {
		cmd.Flags().String("body", "", "JSON request body")
		if err := json.Unmarshal(s.Properties, &bodyProps); err == nil {
			for name, prop := range bodyProps {
				if prop.Type == "object" {
					continue
				}
				RegisterFlag(cmd, name, prop, paramTypes, hostname, scheme, envelopeCompletions)
			}
		}
		// Mark required body properties as required cobra flags
		for _, req := range s.Required {
			if _, exists := bodyProps[req]; exists {
				MarkRequired(cmd, req)
			}
		}
	}

	schemaCopy := s
	bodyPropsCopy := bodyProps
	paramTypesCopy := paramTypes

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		reqURL := ResolveScheme(*scheme, *hostname) + "://" + *hostname + schemaCopy.Path

		// Replace path parameters
		if schemaCopy.Parameters != nil && schemaCopy.Parameters.Path != nil {
			for name := range schemaCopy.Parameters.Path.Properties {
				fn := FlagName(name)
				val := GetFlagValue(cmd, fn, paramTypesCopy[fn])
				reqURL = strings.Replace(reqURL, "{"+name+"}", url.PathEscape(val), 1)
			}
		}

		// Build query parameters
		params := url.Values{}
		if schemaCopy.Parameters != nil && schemaCopy.Parameters.Query != nil {
			for name := range schemaCopy.Parameters.Query.Properties {
				fn := FlagName(name)
				if !cmd.Flags().Changed(fn) {
					continue
				}
				val := GetFlagValue(cmd, fn, paramTypesCopy[fn])
				if val != "" {
					params.Set(name, val)
				}
			}
		}
		if len(params) > 0 {
			reqURL += "?" + params.Encode()
		}

		// Build request body for write operations (buffered for potential retry).
		var bodyData []byte
		if schemaCopy.Method == http.MethodPost || schemaCopy.Method == http.MethodPut {
			bodyStr, _ := cmd.Flags().GetString("body")
			if bodyStr != "" {
				bodyData = []byte(bodyStr)
			} else if bodyPropsCopy != nil {
				body := map[string]interface{}{}
				for name, prop := range bodyPropsCopy {
					fn := FlagName(name)
					if !cmd.Flags().Changed(fn) {
						continue
					}
					switch prop.Type {
					case "integer":
						v, _ := cmd.Flags().GetInt(fn)
						body[name] = v
					case "boolean":
						v, _ := cmd.Flags().GetBool(fn)
						body[name] = v
					case "array":
						// Try StringArray first (for cli_array_mode: repeated), fall back to StringSlice
						v, err := cmd.Flags().GetStringArray(fn)
						if err != nil {
							v, _ = cmd.Flags().GetStringSlice(fn)
						}
						body[name] = v
					default:
						v, _ := cmd.Flags().GetString(fn)
						body[name] = v
					}
				}
				if len(body) > 0 {
					bodyData, _ = json.Marshal(body)
				}
			}
		}

		// executeRequest creates, authenticates, and sends the API request.
		// Returns the raw response for SSE streaming, or status+body for normal requests.
		executeRequest := func() (*http.Response, int, []byte, error) {
			var bodyReader io.Reader
			if len(bodyData) > 0 {
				bodyReader = bytes.NewReader(bodyData)
			}

			req, err := http.NewRequestWithContext(cmd.Context(), schemaCopy.Method, reqURL, bodyReader)
			if err != nil {
				return nil, 0, nil, fmt.Errorf("creating request: %w", err)
			}
			if bodyReader != nil {
				req.Header.Set("Content-Type", "application/json")
			}

			// Resolve tokens: CLI flags take priority, then config file.
			accessTok := *token
			idTok := *idToken
			if accessTok == "" || idTok == "" {
				if cfg, cfgErr := auth.LoadTokenConfig(); cfgErr == nil {
					if accessTok == "" {
						accessTok = cfg.AccessToken
					}
					if idTok == "" {
						idTok = cfg.IDToken
					}
				}
			}
			if accessTok != "" {
				req.Header.Set("Authorization", "Bearer "+accessTok)
			}
			if idTok != "" {
				req.Header.Set("X-Id-Token", idTok)
			}

			req.Header.Set("X-Client-Type", "cli")
			if *admin {
				req.Header.Set("X-Admin-Mode", "true")
			}
			if *assumeRole != "" {
				req.Header.Set("X-Assume-Role", *assumeRole)
			}

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return nil, 0, nil, fmt.Errorf("request failed: %w", err)
			}

			// For SSE streams, return the response without reading the body
			if resp.Header.Get("Content-Type") == "text/event-stream" {
				return resp, resp.StatusCode, nil, nil
			}

			defer func() { _ = resp.Body.Close() }()
			respBody, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, 0, nil, fmt.Errorf("reading response: %w", err)
			}

			return nil, resp.StatusCode, respBody, nil
		}

		resp, status, respBody, err := executeRequest()
		if err != nil {
			return err
		}

		// Auto-login on 401 when no explicit token flags were passed.
		if status == http.StatusUnauthorized && *token == "" && *idToken == "" {
			apiBase := ResolveScheme(*scheme, *hostname) + "://" + *hostname
			if reauthErr := reauthenticate(cmd, apiBase); reauthErr != nil {
				return fmt.Errorf("login failed: %w", reauthErr)
			}
			resp, status, respBody, err = executeRequest()
			if err != nil {
				return err
			}
		}

		// Handle errors with a human-friendly format
		if status >= http.StatusBadRequest {
			if resp != nil {
				_ = resp.Body.Close()
			}
			return FormatErrorResponse(status, respBody)
		}

		// Handle SSE streaming (e.g., --follow for logs)
		if resp != nil {
			defer func() { _ = resp.Body.Close() }()
			scanner := bufio.NewScanner(resp.Body)
			for scanner.Scan() {
				line := scanner.Text()
				if strings.HasPrefix(line, "data: ") {
					fmt.Println(line[6:])
				}
			}
			return scanner.Err()
		}

		// Format output
		outputFmt, _ := cmd.Flags().GetString("output")
		if outputFmt == "" {
			outputFmt = "json"
		}

		if outputFmt == "table" {
			PrintTable(respBody)
		} else {
			var pretty bytes.Buffer
			if json.Indent(&pretty, respBody, "", "  ") == nil {
				fmt.Println(pretty.String())
			} else {
				fmt.Print(string(respBody))
				fmt.Println()
			}
		}

		return nil
	}

	return cmd
}

// reauthenticate tries a silent refresh first — using whatever refresh token is cached —
// and only falls back to a full interactive browser login if there's no refresh token
// cached or the provider rejects it (expired/revoked).
func reauthenticate(cmd *cobra.Command, apiBase string) error {
	if cfg, cfgErr := auth.LoadTokenConfig(); cfgErr == nil && cfg.RefreshToken != "" {
		if _, refreshErr := auth.RefreshTokens(apiBase, cfg.RefreshToken); refreshErr == nil {
			return nil
		}
	}

	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Not authenticated. Starting login...\n")
	return DoAPILogin(apiBase)
}

// RegisterGroupFlags registers all flags from a parameter group and marks required ones.
func RegisterGroupFlags(cmd *cobra.Command, group *ParamGroup, paramTypes map[string]string, hostname, scheme *string, envelopeCompletions map[string]*CompletionDirective) {
	for name, prop := range group.Properties {
		RegisterFlag(cmd, name, prop, paramTypes, hostname, scheme, envelopeCompletions)
	}
	for _, req := range group.Required {
		MarkRequired(cmd, req)
	}
}

// RegisterFlag registers a single typed Cobra flag based on a Property descriptor.
// Completion priority: inline prop.Completion > envelopeCompletions[name] > static prop.Enum.
func RegisterFlag(cmd *cobra.Command, name string, prop Property, paramTypes map[string]string, hostname, scheme *string, envelopeCompletions map[string]*CompletionDirective) {
	fn := FlagName(name)
	desc := prop.Description
	if len(prop.Enum) > 0 {
		desc += " (" + strings.Join(prop.Enum, ", ") + ")"
	}

	switch prop.Type {
	case "integer":
		defVal := 0
		if prop.Default != nil {
			if f, ok := prop.Default.(float64); ok {
				defVal = int(f)
			}
		}
		if prop.CLIShorthand != "" {
			cmd.Flags().IntP(fn, prop.CLIShorthand, defVal, desc)
		} else {
			cmd.Flags().Int(fn, defVal, desc)
		}
		paramTypes[fn] = "integer"
	case "boolean":
		defVal := false
		if prop.Default != nil {
			if b, ok := prop.Default.(bool); ok {
				defVal = b
			}
		}
		if prop.CLIShorthand != "" {
			cmd.Flags().BoolP(fn, prop.CLIShorthand, defVal, desc)
		} else {
			cmd.Flags().Bool(fn, defVal, desc)
		}
		paramTypes[fn] = "boolean"
	case "array":
		arrayDesc := prop.Description
		if prop.Items != nil && len(prop.Items.Enum) > 0 {
			arrayDesc += " (" + strings.Join(prop.Items.Enum, ", ") + ")"
		}
		if prop.CLIArrayMode == "repeated" {
			// Use StringArray to avoid comma-splitting (important for --set values)
			cmd.Flags().StringArray(fn, nil, arrayDesc)
		} else {
			cmd.Flags().StringSlice(fn, nil, arrayDesc)
		}
		paramTypes[fn] = "array"
	default:
		defVal := ""
		if prop.Default != nil {
			defVal = fmt.Sprintf("%v", prop.Default)
		}
		if prop.CLIShorthand != "" {
			cmd.Flags().StringP(fn, prop.CLIShorthand, defVal, desc)
		} else {
			cmd.Flags().String(fn, defVal, desc)
		}
		paramTypes[fn] = "string"
	}

	// Register shell completions: inline > envelope > static enum
	directive := prop.Completion
	if directive == nil && envelopeCompletions != nil {
		directive = envelopeCompletions[name] // name is the original snake_case parameter name
	}
	switch {
	case directive != nil:
		d := directive
		cf := fn
		_ = cmd.RegisterFlagCompletionFunc(fn, func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			values, err := ExecuteCompletion(d, cmd, *hostname, *scheme, cf, toComplete)
			if err != nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			// For path-like completions (values containing "/"), don't add a
			// trailing space so the user can keep tabbing into deeper paths.
			for _, v := range values {
				if strings.Contains(v, "/") {
					return values, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveNoSpace
				}
			}
			return values, cobra.ShellCompDirectiveNoFileComp
		})
	case len(prop.Enum) > 0:
		values := prop.Enum
		_ = cmd.RegisterFlagCompletionFunc(fn, func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return values, cobra.ShellCompDirectiveNoFileComp
		})
	case len(prop.Examples) > 0:
		examples := prop.Examples
		_ = cmd.RegisterFlagCompletionFunc(fn, func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return examples, cobra.ShellCompDirectiveNoFileComp
		})
	default:
		// Suppress file completion for flags without explicit completions
		_ = cmd.RegisterFlagCompletionFunc(fn, func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		})
	}
}

// ResolveScheme auto-detects http vs https from the hostname.
func ResolveScheme(scheme, hostname string) string {
	if scheme != "" {
		return scheme
	}
	host := strings.Split(hostname, ":")[0]
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return "http"
	}
	return "https"
}

// GetFlagValue reads a typed flag and converts it to a string.
func GetFlagValue(cmd *cobra.Command, name, typ string) string {
	switch typ {
	case "integer":
		v, _ := cmd.Flags().GetInt(name)
		return strconv.Itoa(v)
	case "boolean":
		v, _ := cmd.Flags().GetBool(name)
		return strconv.FormatBool(v)
	default:
		v, _ := cmd.Flags().GetString(name)
		return v
	}
}
