package rbac

import "github.com/justadvancetechnology/ja-platform-api/internal/domain"

// AccessLevel represents the level of access a role has to a project.
// Values come from the terragrunt config (infisical.role or custom_teams[].secret_role).
type AccessLevel string

// Access levels as they appear in the terragrunt config.
const (
	AccessLevelAdmin     AccessLevel = "admin"
	AccessLevelDevOps    AccessLevel = "devops"
	AccessLevelDeveloper AccessLevel = "developer"
	AccessLevelIntern    AccessLevel = "intern"
)

// Valid returns true if the access level is a known value.
func (a AccessLevel) Valid() bool {
	switch a {
	case AccessLevelAdmin, AccessLevelDevOps, AccessLevelDeveloper, AccessLevelIntern:
		return true
	case secretRoleOptOut:
		// "none" is a valid config value but not an access level: it grants nothing,
		// so callers must not treat it as a level they can widen from.
		return false
	}
	return false
}

// EnvironmentPermissions defines what actions are allowed in a specific environment.
type EnvironmentPermissions struct {
	Read    bool `json:"read"`
	Write   bool `json:"write"`
	Logs    bool `json:"logs"`
	Secrets bool `json:"secrets"`
}

// ProjectAccess describes a role's access to a specific project.
type ProjectAccess struct {
	Project      *domain.Project                   `json:"-"`
	AccessLevel  AccessLevel                       `json:"access_level"`
	Environments map[string]EnvironmentPermissions `json:"environments"`
	Namespaces   []string                          `json:"namespaces,omitempty"` // scoped namespaces from repo config; empty = all (own-project only)
	OwnProject   bool                              `json:"-"`                    // true if this is the role's own project (not cross-project)
}

// SecretPermissions defines read/write access for secrets in a specific environment.
type SecretPermissions struct {
	Read  bool `json:"read"`
	Write bool `json:"write"`
}

// SecretPathAccess represents access to a set of secret paths sharing the same permissions.
type SecretPathAccess struct {
	Paths        []string                     `json:"paths"`
	Environments map[string]SecretPermissions `json:"environments"`
}

// SecretProjectAccess groups all secret path access a role has in a project.
type SecretProjectAccess struct {
	Project *domain.Project    `json:"-"`
	Paths   []SecretPathAccess `json:"paths"`
}

// RolePolicy describes what a single role can access.
type RolePolicy struct {
	RoleName      string                `json:"role_name"`
	SourceProject *domain.Project       `json:"-"`
	Projects      []ProjectAccess       `json:"projects"`
	Secrets       []SecretProjectAccess `json:"secrets,omitempty"`
}

// Policy is the full computed RBAC policy.
// Immutable after construction — replaced atomically on refresh.
type Policy struct {
	Roles map[string]*RolePolicy `json:"roles"`
}

// GetProjectAccess returns the ProjectAccess for a given role and normalized project ID.
// Uses three match strategies in priority order:
//  1. Exact project ID match (e.g., "advancetechie2" matches Project.ID "advancetechie2")
//  2. Namespace match: normalizedProjectID matches an entry in Namespaces
//     (e.g., "advancetechie2_ansible" matches Namespaces ["advancetechie2-ansible"] after normalization)
//  3. Group match: when Namespaces is empty (own-project role), matches any ID
//     whose group prefix matches Project.Group (e.g., "advancetechie2_ansible" has group "advancetechie2"
//     which matches Project.Group "advancetechie2")
//
// Returns nil if the role has no access to the project.
func (p *Policy) GetProjectAccess(roleName, normalizedProjectID string) *ProjectAccess {
	if p == nil {
		return nil
	}
	rp, ok := p.Roles[roleName]
	if !ok {
		return nil
	}

	// Strategy 1: exact project ID match (only for entries without namespace scoping)
	// Entries with Namespaces are cross-project and should only match via strategy 2.
	for i := range rp.Projects {
		pa := &rp.Projects[i]
		if len(pa.Namespaces) > 0 {
			continue // namespace-scoped — use strategy 2
		}
		if pa.Project != nil && pa.Project.ID == normalizedProjectID {
			return pa
		}
	}

	// Strategy 2: namespace match (cross-project scoped access)
	for i := range rp.Projects {
		pa := &rp.Projects[i]
		for _, ns := range pa.Namespaces {
			if NormalizeProjectID(ns) == normalizedProjectID {
				return pa
			}
		}
	}

	// Strategy 3: group match for own-project roles only (empty Namespaces = all namespaces in group)
	// Cross-project entries with empty Namespaces are NOT matched — no namespaces = no access.
	for i := range rp.Projects {
		pa := &rp.Projects[i]
		if !pa.OwnProject {
			continue // only own-project roles get group-wide access
		}
		if pa.Project != nil && pa.Project.Group != "" {
			// Check if the normalizedProjectID starts with the project's group prefix
			// e.g., "advancetechie2_ansible" starts with "advancetechie2" (group), and "advancetechie2" is followed by "_" or is the entire string
			group := pa.Project.Group
			if normalizedProjectID == group {
				return pa // exact group match (e.g., looking up "advancetechie2" against project "advancetechie2")
			}
			if len(normalizedProjectID) > len(group) && normalizedProjectID[:len(group)] == group && normalizedProjectID[len(group)] == '_' {
				return pa // prefix match (e.g., "advancetechie2_ansible" starts with "advancetechie2_")
			}
		}
	}

	return nil
}
