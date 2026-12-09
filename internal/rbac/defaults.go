package rbac

// Environments is the list of known environments.
var Environments = []string{"dev", "staging", "prod"}

// DefaultEnvironmentPermissions returns the default per-environment permission map
// for a given access level.
func DefaultEnvironmentPermissions(level AccessLevel) map[string]EnvironmentPermissions {
	perms := make(map[string]EnvironmentPermissions, len(Environments))
	for _, env := range Environments {
		perms[env] = EnvironmentPermissions{} // all false
	}

	switch level {
	case AccessLevelAdmin:
		perms["dev"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}
		perms["staging"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}
		perms["prod"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}
	case AccessLevelDevOps:
		perms["dev"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}
		perms["staging"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}
		perms["prod"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: true}
	case AccessLevelDeveloper:
		// Logs: dev + staging (matches current validLogsSuffixes)
		perms["dev"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: false}
		perms["staging"] = EnvironmentPermissions{Read: true, Write: true, Logs: true, Secrets: false}
		// prod: all false (default)
	case AccessLevelIntern:
		perms["dev"] = EnvironmentPermissions{Read: true, Write: false, Logs: false, Secrets: false}
		// staging, prod: all false (default)
	case secretRoleOptOut:
		// "none" is an explicit opt-out: every environment stays denied.
	}

	return perms
}

// DefaultSecretPermissions returns the default per-environment secret permission map.
func DefaultSecretPermissions(level AccessLevel) map[string]SecretPermissions {
	perms := make(map[string]SecretPermissions, len(Environments))
	for _, env := range Environments {
		perms[env] = SecretPermissions{}
	}

	switch level {
	case AccessLevelAdmin, AccessLevelDevOps:
		for _, env := range Environments {
			perms[env] = SecretPermissions{Read: true, Write: true}
		}
	case AccessLevelDeveloper:
		perms["dev"] = SecretPermissions{Read: true, Write: true}
		perms["staging"] = SecretPermissions{Read: true, Write: false}
		// Developers must not read prod secrets (mirrors DefaultEnvironmentPermissions,
		// which already denies developer any prod access).
		perms["prod"] = SecretPermissions{Read: false, Write: false}
	case AccessLevelIntern:
		perms["dev"] = SecretPermissions{Read: true, Write: false}
	case secretRoleOptOut:
		// "none" is an explicit opt-out: no secret access in any environment.
	}
	return perms
}
