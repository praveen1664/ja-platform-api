package rbac

import "testing"

func TestDefaultEnvironmentPermissions(t *testing.T) {
	tests := []struct {
		level AccessLevel
		env   string
		want  EnvironmentPermissions
	}{
		// admin: full access all envs
		{AccessLevelAdmin, "dev", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}},
		{AccessLevelAdmin, "staging", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}},
		{AccessLevelAdmin, "prod", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}},
		// devops: full access all envs
		{AccessLevelDevOps, "dev", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}},
		{AccessLevelDevOps, "staging", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}},
		{AccessLevelDevOps, "prod", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}},
		// developer: read+write+logs dev+staging, no prod access
		{AccessLevelDeveloper, "dev", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: false}},
		{AccessLevelDeveloper, "staging", EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: false}},
		{AccessLevelDeveloper, "prod", EnvironmentPermissions{Read: false, Write: false, Logs: false, Secrets: false}},
		// intern: read dev only
		{AccessLevelIntern, "dev", EnvironmentPermissions{Read: true, Write: false, Logs: false, Secrets: false}},
		{AccessLevelIntern, "staging", EnvironmentPermissions{Read: false, Write: false, Logs: false, Secrets: false}},
		{AccessLevelIntern, "prod", EnvironmentPermissions{Read: false, Write: false, Logs: false, Secrets: false}},
	}
	for _, tt := range tests {
		t.Run(string(tt.level)+"/"+tt.env, func(t *testing.T) {
			envMap := DefaultEnvironmentPermissions(tt.level)
			got, ok := envMap[tt.env]
			if !ok {
				t.Fatalf("missing environment %q in result", tt.env)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDefaultEnvironmentPermissions_InvalidLevel(t *testing.T) {
	envMap := DefaultEnvironmentPermissions(AccessLevel("unknown"))
	for _, env := range []string{"dev", "staging", "prod"} {
		if perms, ok := envMap[env]; ok {
			if perms.Read || perms.Write || perms.Logs || perms.Secrets {
				t.Errorf("invalid level should have no permissions in %s, got %+v", env, perms)
			}
		}
	}
}

func TestDefaultSecretPermissions(t *testing.T) {
	tests := []struct {
		level AccessLevel
		env   string
		want  SecretPermissions
	}{
		// admin: read+write all envs
		{AccessLevelAdmin, "dev", SecretPermissions{Read: true, Write: true}},
		{AccessLevelAdmin, "staging", SecretPermissions{Read: true, Write: true}},
		{AccessLevelAdmin, "prod", SecretPermissions{Read: true, Write: true}},
		// devops: read+write all envs
		{AccessLevelDevOps, "dev", SecretPermissions{Read: true, Write: true}},
		{AccessLevelDevOps, "staging", SecretPermissions{Read: true, Write: true}},
		{AccessLevelDevOps, "prod", SecretPermissions{Read: true, Write: true}},
		// developer: read+write dev, read-only staging, no prod access
		{AccessLevelDeveloper, "dev", SecretPermissions{Read: true, Write: true}},
		{AccessLevelDeveloper, "staging", SecretPermissions{Read: true, Write: false}},
		{AccessLevelDeveloper, "prod", SecretPermissions{Read: false, Write: false}},
		// intern: read dev only
		{AccessLevelIntern, "dev", SecretPermissions{Read: true, Write: false}},
		{AccessLevelIntern, "staging", SecretPermissions{Read: false, Write: false}},
		{AccessLevelIntern, "prod", SecretPermissions{Read: false, Write: false}},
	}
	for _, tt := range tests {
		t.Run(string(tt.level)+"/"+tt.env, func(t *testing.T) {
			secMap := DefaultSecretPermissions(tt.level)
			got, ok := secMap[tt.env]
			if !ok {
				t.Fatalf("missing environment %q in result", tt.env)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDefaultSecretPermissions_InvalidLevel(t *testing.T) {
	secMap := DefaultSecretPermissions(AccessLevel("unknown"))
	for _, env := range []string{"dev", "staging", "prod"} {
		if perms, ok := secMap[env]; ok {
			if perms.Read || perms.Write {
				t.Errorf("invalid level should have no secret permissions in %s, got %+v", env, perms)
			}
		}
	}
}
