package rbac

import "testing"

func TestMatchSecretPath(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		path    string
		want    bool
	}{
		// ** (double star) matches any depth
		{
			name:    "github/** matches nested path",
			pattern: "/github/**",
			path:    "/github/shared/key1",
			want:    true,
		},
		{
			name:    "github/** matches deeper nested path",
			pattern: "/github/**",
			path:    "/github/workflows/repo/key2",
			want:    true,
		},
		{
			name:    "github/** matches direct child",
			pattern: "/github/**",
			path:    "/github/secret",
			want:    true,
		},
		{
			name:    "github/** matches prefix exactly",
			pattern: "/github/**",
			path:    "/github",
			want:    true,
		},
		{
			name:    "github/** does not match different prefix",
			pattern: "/github/**",
			path:    "/apps/foo",
			want:    false,
		},

		// Namespace-specific patterns
		{
			name:    "apps/advancetechie1-yokai/** matches secret in namespace",
			pattern: "/apps/advancetechie1-yokai/**",
			path:    "/apps/advancetechie1-yokai/db_password",
			want:    true,
		},
		{
			name:    "apps/advancetechie1-yokai/** does NOT match similar namespace prefix",
			pattern: "/apps/advancetechie1-yokai/**",
			path:    "/apps/advancetechie1-yokai-demo/key",
			want:    false,
		},
		{
			name:    "apps/advancetechie1-yokai/** matches nested path",
			pattern: "/apps/advancetechie1-yokai/**",
			path:    "/apps/advancetechie1-yokai/sub/key",
			want:    true,
		},

		// Repo-specific workflow patterns
		{
			name:    "workflows/yokai-dash/** matches secret in repo",
			pattern: "/github/workflows/yokai-dash/**",
			path:    "/github/workflows/yokai-dash/secret1",
			want:    true,
		},
		{
			name:    "workflows/yokai-dash/** does NOT match similar repo name",
			pattern: "/github/workflows/yokai-dash/**",
			path:    "/github/workflows/yokai-dashboard/secret1",
			want:    false,
		},

		// apps/** broad pattern
		{
			name:    "apps/** matches any app secret",
			pattern: "/apps/**",
			path:    "/apps/advancetechie1-yokai/db_password",
			want:    true,
		},
		{
			name:    "apps/** matches deeply nested secret",
			pattern: "/apps/**",
			path:    "/apps/a/b/c/key",
			want:    true,
		},

		// Single-level wildcard via filepath.Match
		{
			name:    "single * matches one level",
			pattern: "/apps/*/key",
			path:    "/apps/foo/key",
			want:    true,
		},
		{
			name:    "single * does not match multiple levels",
			pattern: "/apps/*/key",
			path:    "/apps/foo/bar/key",
			want:    false,
		},

		// Exact match
		{
			name:    "exact path match",
			pattern: "/apps/foo/key",
			path:    "/apps/foo/key",
			want:    true,
		},
		{
			name:    "exact path no match",
			pattern: "/apps/foo/key",
			path:    "/apps/foo/other",
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MatchSecretPath(tt.pattern, tt.path)
			if got != tt.want {
				t.Errorf("MatchSecretPath(%q, %q) = %v, want %v", tt.pattern, tt.path, got, tt.want)
			}
		})
	}
}
