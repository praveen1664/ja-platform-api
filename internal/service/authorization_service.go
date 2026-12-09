package service

import (
	"github.com/justadvancetechnology/ja-platform-api/internal/authctx"
	"github.com/justadvancetechnology/ja-platform-api/internal/rbac"
	"github.com/justadvancetechnology/ja-platform-api/internal/util"
)

// AuthorizationServiceInterface defines the contract for authorization checks.
type AuthorizationServiceInterface interface {
	// CanWrite checks if the user has write permission for the given project.
	// Returns true if ANY environment has Write=true for the project.
	CanWrite(user *authctx.User, projectID string) bool

	// CanWriteToCluster checks if the user has write permission for the given project
	// on a specific cluster.
	CanWriteToCluster(user *authctx.User, projectID string, cluster string) bool

	// CanReadFromCluster checks if the user has read permission for the given project
	// on a specific cluster.
	CanReadFromCluster(user *authctx.User, projectID string, cluster string) bool

	// CanReadSecrets checks if the user can view secret values for the given project
	// on a specific cluster.
	CanReadSecrets(user *authctx.User, projectID string, cluster string) bool

	// CanReadLogs checks if the user can read container logs for the given project
	// on a specific cluster.
	CanReadLogs(user *authctx.User, projectID string, cluster string) bool

	// CanReadProject checks if the user has any read access to the given project.
	// Returns true if ANY environment has Read=true for the project.
	CanReadProject(user *authctx.User, projectID string) bool

	// CanReadAnyProjectInGroup checks if the user has read access to ANY project
	// whose domain.Project.Group matches the given group name.
	CanReadAnyProjectInGroup(user *authctx.User, group string) bool

	// CanAccessSecret checks if the user can access a specific secret path in a project.
	// Set write=true for write access, write=false for read access.
	CanAccessSecret(user *authctx.User, projectID string, path string, env string, write bool) bool

	// CanAccessAnySecret checks if the user has any secret access for the given project.
	// Used for filtering project lists.
	CanAccessAnySecret(user *authctx.User, projectID string) bool
}

// AuthorizationService implements authorization checks backed by RBAC policy lookups.
type AuthorizationService struct {
	rbac *rbac.Service
}

// NewAuthorizationService creates a new authorization service backed by the given RBAC service.
func NewAuthorizationService(rbacService *rbac.Service) *AuthorizationService {
	return &AuthorizationService{rbac: rbacService}
}

// CanWrite checks if the user has write permission for the given project in any environment.
func (s *AuthorizationService) CanWrite(user *authctx.User, projectID string) bool {
	if user == nil {
		return false
	}
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		// Read tier is deliberately enough here. Both call sites — project config
		// update and ArgoCD project creation — can only open a pull request, which
		// still needs human review and merge, so what they grant is the ability to
		// *propose* a change rather than to make one. Requiring full tier bought no
		// protection: it only stopped read-tier admins (and read-capped service
		// credentials, i.e. the bots and MCP) from raising a PR at all.
		// Operations that do mutate directly are gated elsewhere and still require
		// full tier: CanWriteToCluster for deployments, CanAccessSecret for secrets.
		if user.EffectiveAdminTier(role) >= rbac.AdminTierRead {
			return true
		}
		access := s.rbac.GetProjectAccess(role, normalized)
		if access == nil {
			continue
		}
		for _, perms := range access.Environments {
			if perms.Write {
				return true
			}
		}
	}
	return false
}

// CanWriteToCluster checks if the user has write permission for the given project
// on a specific cluster.
func (s *AuthorizationService) CanWriteToCluster(user *authctx.User, projectID, cluster string) bool {
	if user == nil {
		return false
	}
	env := util.ArgoCD.ExtractEnvironment(cluster)
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierFull {
			return true
		}
		access := s.rbac.GetProjectAccess(role, normalized)
		if access == nil {
			continue
		}
		if perms, ok := access.Environments[env]; ok && perms.Write {
			return true
		}
	}
	return false
}

// CanReadFromCluster checks if the user has read permission for the given project
// on a specific cluster.
func (s *AuthorizationService) CanReadFromCluster(user *authctx.User, projectID, cluster string) bool {
	if user == nil {
		return false
	}
	env := util.ArgoCD.ExtractEnvironment(cluster)
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierRead {
			return true
		}
		access := s.rbac.GetProjectAccess(role, normalized)
		if access == nil {
			continue
		}
		if perms, ok := access.Environments[env]; ok && perms.Read {
			return true
		}
	}
	return false
}

// CanReadSecrets checks if the user can view secret values for the given project
// on a specific cluster.
func (s *AuthorizationService) CanReadSecrets(user *authctx.User, projectID, cluster string) bool {
	if user == nil {
		return false
	}
	env := util.ArgoCD.ExtractEnvironment(cluster)
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierFull {
			return true
		}
		access := s.rbac.GetProjectAccess(role, normalized)
		if access == nil {
			continue
		}
		if perms, ok := access.Environments[env]; ok && perms.Secrets {
			return true
		}
	}
	return false
}

// CanReadLogs checks if the user can read container logs for the given project
// on a specific cluster.
func (s *AuthorizationService) CanReadLogs(user *authctx.User, projectID, cluster string) bool {
	if user == nil {
		return false
	}
	env := util.ArgoCD.ExtractEnvironment(cluster)
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierFull {
			return true
		}
		access := s.rbac.GetProjectAccess(role, normalized)
		if access == nil {
			continue
		}
		if perms, ok := access.Environments[env]; ok && perms.Logs {
			return true
		}
	}
	return false
}

// CanReadProject checks if the user has any read access to the given project.
// Unlike CanReadFromCluster, this does not require a cluster context.
func (s *AuthorizationService) CanReadProject(user *authctx.User, projectID string) bool {
	if user == nil {
		return false
	}
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierRead {
			return true
		}
		access := s.rbac.GetProjectAccess(role, normalized)
		if access == nil {
			continue
		}
		for _, perms := range access.Environments {
			if perms.Read {
				return true
			}
		}
	}
	return false
}

// CanReadAnyProjectInGroup checks if the user has read access to ANY project
// whose domain.Project.Group matches the given group name.
func (s *AuthorizationService) CanReadAnyProjectInGroup(user *authctx.User, group string) bool {
	if user == nil || group == "" {
		return false
	}
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierRead {
			return true
		}
		rp := s.rbac.GetRolePolicy(role)
		if rp == nil {
			continue
		}
		for i := range rp.Projects {
			pa := &rp.Projects[i]
			if pa.Project != nil && pa.Project.Group == group {
				for _, perms := range pa.Environments {
					if perms.Read {
						return true
					}
				}
			}
		}
	}
	return false
}

// CanAccessSecret checks if the user can access a specific secret path in a project.
func (s *AuthorizationService) CanAccessSecret(user *authctx.User, projectID, path, env string, write bool) bool {
	if user == nil {
		return false
	}
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierFull {
			return true
		}

		rp := s.rbac.GetRolePolicy(role)
		if rp == nil {
			continue
		}

		for _, sa := range rp.Secrets {
			if sa.Project == nil {
				continue
			}
			// Match by filename-derived ID or by Infisical workspace slug
			// (e.g., project_advancetechie1.yaml has ID="advancetechie1" but infisical.slug="advancetechie1-1").
			if sa.Project.ID != normalized && sa.Project.InfisicalSlug() != projectID {
				continue
			}
			for _, pa := range sa.Paths {
				envPerms, ok := pa.Environments[env]
				if !ok {
					continue
				}
				if write && !envPerms.Write {
					continue
				}
				if !write && !envPerms.Read {
					continue
				}

				for _, pattern := range pa.Paths {
					if rbac.MatchSecretPath(pattern, path) {
						return true
					}
				}
			}
		}
	}
	return false
}

// CanAccessAnySecret checks if the user has any secret access for the given project.
func (s *AuthorizationService) CanAccessAnySecret(user *authctx.User, projectID string) bool {
	if user == nil {
		return false
	}
	normalized := rbac.NormalizeProjectID(projectID)
	for _, role := range s.resolveRoles(user) {
		if user.EffectiveAdminTier(role) >= rbac.AdminTierFull {
			return true
		}

		rp := s.rbac.GetRolePolicy(role)
		if rp == nil {
			continue
		}

		for _, sa := range rp.Secrets {
			if sa.Project == nil {
				continue
			}
			if sa.Project.ID == normalized || sa.Project.InfisicalSlug() == projectID {
				return true
			}
		}
	}
	return false
}

// resolveRoles returns the effective roles for authorization.
// If AssumeRole is set, only that role is used; otherwise the user's groups are used.
func (s *AuthorizationService) resolveRoles(user *authctx.User) []string {
	if user.AssumeRole != "" {
		return []string{user.AssumeRole}
	}
	return user.Groups
}
