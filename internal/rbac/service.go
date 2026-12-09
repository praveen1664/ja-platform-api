package rbac

import (
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/rs/zerolog/log"

	"github.com/justadvancetechnology/ja-platform-api/internal/domain"
)

// AdminTier is the level of cross-project access a role is granted when admin
// mode is enabled. Tiers are ordered: a higher tier includes every capability
// of the lower tiers.
type AdminTier int

// Admin tiers, ordered: each tier includes everything the lower tiers grant.
const (
	AdminTierNone AdminTier = iota // not an admin role
	// AdminTierRead grants cross-project read of non-secret resources, plus the
	// ability to propose changes that are merged by someone else: opening a pull
	// request for a project config or a new ArgoCD project. It never grants a
	// direct mutation.
	AdminTierRead
	AdminTierFull // full cross-project access (read, write, logs, secrets)
)

// adminRoleTiers maps admin roles to the tier they grant in admin mode.
// A role absent from the map is AdminTierNone.
var adminRoleTiers = map[string]AdminTier{
	"role_ja_platform_devops": AdminTierRead,
	"role_ja_admin":           AdminTierFull,
}

// AdminTierOf returns the admin tier granted by a single role
// (AdminTierNone if the role is not an admin role).
func AdminTierOf(role string) AdminTier {
	return adminRoleTiers[role]
}

// MaxAdminTier returns the highest admin tier among the given roles.
func MaxAdminTier(roles []string) AdminTier {
	best := AdminTierNone
	for _, r := range roles {
		if t := AdminTierOf(r); t > best {
			best = t
		}
	}
	return best
}

// String renders the tier as the lowercase token used by the API surface
// (/me response, audit logs): "none", "read", or "full".
func (t AdminTier) String() string {
	switch t {
	case AdminTierRead:
		return "read"
	case AdminTierFull:
		return "full"
	default:
		return "none"
	}
}

// secretRoleOptOut is the documented infisical.role value that explicitly denies
// secret access to a role that would otherwise get it by suffix default. Any
// other unrecognized value is treated as a likely typo and logged.
const secretRoleOptOut AccessLevel = "none"

// Service builds and maintains the computed RBAC policy.
type Service struct {
	policy atomic.Pointer[Policy]
}

// NewService creates a new RBAC service and builds the initial policy.
func NewService(initialProjects []domain.Project) *Service {
	svc := &Service{}
	policy := BuildPolicy(initialProjects)
	svc.policy.Store(policy)
	return svc
}

// OnProjectCacheRefresh rebuilds the policy when the project cache changes.
// Intended to be registered as a CacheListener on ProjectService.
func (s *Service) OnProjectCacheRefresh(projects []domain.Project) {
	policy := BuildPolicy(projects)
	s.policy.Store(policy)
	log.Info().Int("roles", len(policy.Roles)).Msg("RBAC policy rebuilt")
}

// GetPolicy returns the current immutable policy.
func (s *Service) GetPolicy() *Policy {
	return s.policy.Load()
}

// GetProjectAccess is a convenience method that delegates to the current policy.
func (s *Service) GetProjectAccess(roleName, normalizedProjectID string) *ProjectAccess {
	return s.policy.Load().GetProjectAccess(roleName, normalizedProjectID)
}

// GetRolePolicy returns the RolePolicy for a given role name, or nil if not found.
func (s *Service) GetRolePolicy(roleName string) *RolePolicy {
	p := s.policy.Load()
	if p == nil {
		return nil
	}
	return p.Roles[roleName]
}

// NOTE: a HasAdminRole(groups) helper used to live here and was removed
// deliberately. Deciding admin capability from group names alone cannot account
// for a credential's AdminCap ceiling, so any such helper is a bypass waiting to
// be called. Gate admin on authctx.User.EffectiveAdminTier /
// MaxEffectiveAdminTier instead, which fold in both admin mode and the cap.

// BuildPolicy constructs an immutable Policy from a list of projects.
func BuildPolicy(projects []domain.Project) *Policy {
	policy := &Policy{Roles: make(map[string]*RolePolicy)}

	// Pass 1: extract roles defined in each project
	for i := range projects {
		proj := &projects[i]
		rolesRaw, ok := proj.Data["roles"]
		if !ok {
			continue
		}
		rolesMap, ok := rolesRaw.(map[string]interface{})
		if !ok {
			log.Warn().Str("project", proj.ID).Msg("roles field is not a map, skipping")
			continue
		}

		for roleName, roleData := range rolesMap {
			access := extractRoleAccess(roleData, roleName)
			if access.jasLevel == "" || !access.jasLevel.Valid() {
				log.Warn().
					Str("project", proj.ID).
					Str("role", roleName).
					Str("jas_level", string(access.jasLevel)).
					Msg("invalid or missing JAS access level, skipping role")
				continue
			}

			rp := &RolePolicy{
				RoleName:      roleName,
				SourceProject: proj,
				Projects: []ProjectAccess{
					{
						Project:      proj,
						AccessLevel:  access.jasLevel,
						Environments: DefaultEnvironmentPermissions(access.jasLevel),
						OwnProject:   true,
					},
				},
			}

			// Secret access. secretLevel is resolved in extractRoleAccess
			// (explicit infisical.role, else the suffix-derived default). An
			// explicit unrecognized value grants no secrets (opt-out); warn when
			// it looks like a typo rather than the documented "none" opt-out so a
			// mistyped role isn't silently stripped of secret access.
			if access.secretRoleSet && access.secretLevel != secretRoleOptOut && !access.secretLevel.Valid() {
				log.Warn().
					Str("project", proj.ID).
					Str("role", roleName).
					Str("infisical_role", string(access.secretLevel)).
					Msg("unrecognized infisical.role; role granted no secret access")
			}
			if access.secretLevel != "" && access.secretLevel.Valid() {
				rp.Secrets = []SecretProjectAccess{
					{
						Project: proj,
						Paths: []SecretPathAccess{
							{
								Paths:        []string{"/github/**", "/apps/**"},
								Environments: DefaultSecretPermissions(access.secretLevel),
							},
						},
					},
				}
			}

			policy.Roles[roleName] = rp
		}
	}

	// Pass 2: extract cross-project JAS access from custom_teams
	// Uses the `access` field (GitHub access level) mapped to JAS AccessLevel.
	// Cross-project access REQUIRES namespaces — no namespaces = no JAS resource visibility.
	// This is intentional: without knowing which namespaces a repo deploys to, we can't
	// determine which K8s resources the role should see.
	for i := range projects {
		proj := &projects[i]
		repos := extractRepositories(proj.Data)

		// Collect all namespaces from all repos in the project
		var allNamespaces []string
		for _, repo := range repos {
			allNamespaces = append(allNamespaces, repo.Namespaces...)
		}

		// Project-level custom_teams → scoped to ALL namespaces in the project
		// Skip if no namespaces are defined (no way to scope JAS access)
		if len(allNamespaces) > 0 {
			projectTeams := extractCustomTeams(proj.Data)
			for _, team := range projectTeams {
				jasLevel := GitHubAccessToJASLevel(team.access)
				if jasLevel == "" || !jasLevel.Valid() {
					continue
				}

				rp, ok := policy.Roles[team.name]
				if !ok {
					log.Debug().
						Str("project", proj.ID).
						Str("role", team.name).
						Msg("custom_teams references role not defined in any project, skipping")
					continue
				}

				rp.Projects = append(rp.Projects, ProjectAccess{
					Project:      proj,
					AccessLevel:  jasLevel,
					Environments: DefaultEnvironmentPermissions(jasLevel),
					Namespaces:   allNamespaces,
				})
			}
		}

		// Repo-level custom_teams → scoped to that repo's namespaces only
		// Skip repos without namespaces (no way to scope JAS access)
		for _, repo := range repos {
			if len(repo.Namespaces) == 0 {
				continue
			}
			for _, team := range repo.CustomTeams {
				jasLevel := GitHubAccessToJASLevel(team.access)
				if jasLevel == "" || !jasLevel.Valid() {
					continue
				}

				rp, ok := policy.Roles[team.name]
				if !ok {
					continue
				}

				// Check if project-level already grants access (broader scope)
				alreadyHasAccess := false
				for _, pa := range rp.Projects {
					if pa.Project != nil && pa.Project.ID == proj.ID {
						alreadyHasAccess = true
						break
					}
				}
				if !alreadyHasAccess {
					rp.Projects = append(rp.Projects, ProjectAccess{
						Project:      proj,
						AccessLevel:  jasLevel,
						Environments: DefaultEnvironmentPermissions(jasLevel),
						Namespaces:   repo.Namespaces,
					})
				}
			}
		}
	}

	// Pass 3: build secret paths for cross-project roles.
	// Unlike own-project roles (Pass 1), cross-project secret access is NOT
	// defaulted from the role level: it requires an explicit custom_teams
	// secret_role. Cross-project access is namespace-scoped and higher blast
	// radius, so secrets stay opt-in here on purpose (see JA-1504).
	for i := range projects {
		proj := &projects[i]
		repos := extractRepositories(proj.Data)

		// Project-level custom_teams -> secret paths for ALL repos
		projectTeams := extractCustomTeams(proj.Data)
		for _, team := range projectTeams {
			if team.secretRole == "" {
				continue
			}
			level := AccessLevel(team.secretRole)
			if !level.Valid() {
				continue
			}

			rp, ok := policy.Roles[team.name]
			if !ok {
				continue
			}

			paths := buildSecretPaths(repos, level)
			if len(paths) > 0 {
				rp.Secrets = append(rp.Secrets, SecretProjectAccess{
					Project: proj,
					Paths:   paths,
				})
			}
		}

		// Repo-level custom_teams -> secret paths for specific repos only
		for _, repo := range repos {
			for _, team := range repo.CustomTeams {
				if team.secretRole == "" {
					continue
				}
				level := AccessLevel(team.secretRole)
				if !level.Valid() {
					continue
				}

				rp, ok := policy.Roles[team.name]
				if !ok {
					continue
				}

				singleRepo := []repoInfo{repo}
				paths := buildSecretPaths(singleRepo, level)
				if len(paths) > 0 {
					rp.Secrets = append(rp.Secrets, SecretProjectAccess{
						Project: proj,
						Paths:   paths,
					})
				}
			}
		}
	}

	return policy
}

// repoInfo holds extracted data from a github repository entry.
type repoInfo struct {
	Name        string
	Namespaces  []string
	CustomTeams []customTeamEntry
}

// customTeamEntry holds extracted data from a custom_teams entry.
type customTeamEntry struct {
	name       string
	access     string // GitHub access level (admin, maintain, push, triage, pull)
	secretRole string // Infisical secret role (admin, devops, developer)
}

// GitHubAccessToJASLevel maps a GitHub access level to a JAS AccessLevel for resource visibility.
// Returns empty string if the access level is not recognized.
func GitHubAccessToJASLevel(access string) AccessLevel {
	switch access {
	case "admin":
		return AccessLevelDevOps
	case "maintain", "push":
		return AccessLevelDeveloper
	case "triage", "pull":
		return AccessLevelIntern
	default:
		return ""
	}
}

// roleAccessInfo holds the extracted access levels from a role's config data.
type roleAccessInfo struct {
	jasLevel      AccessLevel // JAS resource visibility (from github.access or role name suffix)
	secretLevel   AccessLevel // effective Infisical secret level: explicit infisical.role, else suffix-derived default
	secretRoleSet bool        // true if infisical.role was explicitly present (distinguishes opt-out/typo from default)
}

// extractRoleAccess gets both the JAS access level and secret access level from a role's config.
// JAS level: github.access (explicit override) → role name suffix (default convention).
// Secret level: explicit infisical.role → role name suffix (default). Note the
// secret default deliberately follows the SUFFIX level, not jasLevel: widening
// github.access must not silently escalate a role's secret access.
func extractRoleAccess(roleData interface{}, roleName string) roleAccessInfo {
	roleMap, ok := roleData.(map[string]interface{})
	if !ok {
		return roleAccessInfo{}
	}

	var info roleAccessInfo

	// JAS resource level: github.access (explicit override) → role name suffix.
	if github, ok := roleMap["github"].(map[string]interface{}); ok {
		if access, ok := github["access"].(string); ok {
			info.jasLevel = GitHubAccessToJASLevel(access)
		}
	}
	suffixLevel := JASLevelFromRoleSuffix(roleName)
	if info.jasLevel == "" {
		info.jasLevel = suffixLevel
	}

	// Secret level: an explicit infisical.role always wins (an unrecognized
	// value is an opt-out that grants no secrets — see secretRoleOptOut). When
	// absent, default to the suffix-derived level so a project's developer/
	// admin/intern/devops role gets its own project's secrets by convention.
	if infisical, ok := roleMap["infisical"].(map[string]interface{}); ok {
		if role, ok := infisical["role"].(string); ok {
			info.secretLevel = AccessLevel(role)
			info.secretRoleSet = true
		}
	}
	if !info.secretRoleSet {
		info.secretLevel = suffixLevel
	}

	return info
}

// JASLevelFromRoleSuffix extracts the JAS access level from the role name's suffix.
// Convention: role_<group>_<suffix> where suffix is admin, devops, developer, or intern.
// Unknown suffixes return empty (role is ignored for JAS access).
func JASLevelFromRoleSuffix(roleName string) AccessLevel {
	idx := strings.LastIndex(roleName, "_")
	if idx == -1 {
		return ""
	}
	suffix := roleName[idx+1:]
	switch suffix {
	case "admin":
		return AccessLevelAdmin
	case "devops":
		return AccessLevelDevOps
	case "developer":
		return AccessLevelDeveloper
	case "intern":
		return AccessLevelIntern
	default:
		return "" // unknown suffix (e.g., role_automation_leader) → no JAS access
	}
}

// extractCustomTeams gets the github.custom_teams entries from project data.
func extractCustomTeams(data map[string]interface{}) []customTeamEntry {
	github, ok := data["github"].(map[string]interface{})
	if !ok {
		return nil
	}
	teamsRaw, ok := github["custom_teams"].([]interface{})
	if !ok {
		return nil
	}

	var entries []customTeamEntry
	for _, t := range teamsRaw {
		team, ok := t.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := team["name"].(string)
		access, _ := team["access"].(string)
		secretRole, _ := team["secret_role"].(string)
		if name == "" {
			continue
		}
		entries = append(entries, customTeamEntry{name: name, access: access, secretRole: secretRole})
	}
	return entries
}

// extractRepositories gets the github.repositories entries from project data.
func extractRepositories(data map[string]interface{}) []repoInfo {
	github, ok := data["github"].(map[string]interface{})
	if !ok {
		return nil
	}
	reposRaw, ok := github["repositories"].([]interface{})
	if !ok {
		return nil
	}

	var repos []repoInfo
	for _, r := range reposRaw {
		repo, ok := r.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := repo["name"].(string)
		if name == "" {
			continue
		}

		ri := repoInfo{Name: name}

		// Extract namespaces
		if nsRaw, ok := repo["namespaces"].([]interface{}); ok {
			for _, ns := range nsRaw {
				if s, ok := ns.(string); ok {
					ri.Namespaces = append(ri.Namespaces, s)
				}
			}
		}

		// Extract repo-level custom_teams
		if teamsRaw, ok := repo["custom_teams"].([]interface{}); ok {
			for _, t := range teamsRaw {
				team, ok := t.(map[string]interface{})
				if !ok {
					continue
				}
				n, _ := team["name"].(string)
				acc, _ := team["access"].(string)
				sr, _ := team["secret_role"].(string)
				if n != "" {
					ri.CustomTeams = append(ri.CustomTeams, customTeamEntry{name: n, access: acc, secretRole: sr})
				}
			}
		}

		repos = append(repos, ri)
	}
	return repos
}

// buildSecretPaths generates SecretPathAccess entries from repositories for a given access level.
func buildSecretPaths(repos []repoInfo, level AccessLevel) []SecretPathAccess {
	var allPaths []string
	for _, repo := range repos {
		allPaths = append(allPaths, fmt.Sprintf("/github/workflows/%s/**", repo.Name))
		for _, ns := range repo.Namespaces {
			allPaths = append(allPaths, fmt.Sprintf("/apps/%s/**", ns))
		}
	}
	if len(allPaths) == 0 {
		return nil
	}

	return []SecretPathAccess{
		{
			Paths:        allPaths,
			Environments: DefaultSecretPermissions(level),
		},
	}
}
