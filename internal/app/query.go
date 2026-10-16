package app

import (
	"context"
	"path/filepath"

	"github.com/ygrip/son/internal/credentials"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonar"
)

// OverviewRequest, IssuesRequest, and IssueRequest all share the same
// shape: Path is optional filesystem context (used only to resolve a
// project binding and root sonar-project.properties — pass "" for a query
// with no repo context, e.g. an MCP call with no Path), Org is an explicit
// --org/MCP org override, ProjectKey is an explicit --project/MCP
// projectKey override.
type OverviewRequest struct {
	Path, Org, ProjectKey, Branch, PR string
}
type IssuesRequest struct {
	Path, Org, ProjectKey, Branch, PR, Severity, Rule, Status string
	NewCode                                                   bool
}
type IssueRequest struct {
	Path, Org, ProjectKey, Key string
}

// resolveBackend resolves an org, its token, and the sonar.Backend adapter
// for it — the common first step of every query method.
func (s Service) resolveBackend(ctx context.Context, path, explicitOrg string) (sonar.Backend, domain.OrgContext, error) {
	org, _, err := s.resolveOrg(ctx, path, explicitOrg)
	if err != nil {
		return nil, domain.OrgContext{}, err
	}
	token, err := credentials.Resolve(org.Token, s.credentialsStore())
	if err != nil {
		return nil, domain.OrgContext{}, err
	}
	backend, err := s.backendFactory()(org, token)
	if err != nil {
		return nil, domain.OrgContext{}, err
	}
	return backend, org, nil
}

// resolveProjectAndRef resolves the target project and validates/builds the
// branch-or-PR ref, shared by every query method. branch and pr are
// mutually exclusive.
func resolveProjectAndRef(ctx context.Context, backend sonar.Backend, path, explicitProjectKey, branch, pr string) (domain.Project, domain.Ref, error) {
	if branch != "" && pr != "" {
		return domain.Project{}, domain.Ref{}, errs.New(errs.Config, "--branch and --pr are mutually exclusive", "Pass only one.", nil)
	}
	key, discovered, err := resolveOrDiscoverProjectKey(path, explicitProjectKey)
	if err != nil {
		return domain.Project{}, domain.Ref{}, err
	}
	project, err := backend.ResolveProject(ctx, key)
	if err != nil {
		if discovered {
			return domain.Project{}, domain.Ref{}, errs.New(errs.Config, "could not discover Sonar project from directory "+filepath.Base(path), "Pass --project, set SONAR_PROJECT_KEY, add sonar.projectKey to root sonar-project.properties, or ensure pom.xml/settings.gradle/directory name matches an existing Sonar project.", err)
		}
		return domain.Project{}, domain.Ref{}, err
	}
	ref, err := backend.ResolveRef(ctx, project.Key, branch, pr)
	if err != nil {
		return domain.Project{}, domain.Ref{}, err
	}
	return project, ref, nil
}

// Overview implements son_overview / `son overview` (§17).
func (s Service) Overview(ctx context.Context, req OverviewRequest) (domain.ProjectOverview, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return domain.ProjectOverview{}, "", err
	}
	project, ref, err := resolveProjectAndRef(ctx, backend, req.Path, req.ProjectKey, req.Branch, req.PR)
	if err != nil {
		return domain.ProjectOverview{}, "", err
	}
	result, err := backend.Overview(ctx, project.Key, ref)
	if err != nil {
		return domain.ProjectOverview{}, "", err
	}
	result.Org = org.Name
	return result, org.Name, nil
}

// Issues implements son_issues / `son issues` (§18).
func (s Service) Issues(ctx context.Context, req IssuesRequest) ([]domain.QueryIssue, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return nil, "", err
	}
	project, ref, err := resolveProjectAndRef(ctx, backend, req.Path, req.ProjectKey, req.Branch, req.PR)
	if err != nil {
		return nil, "", err
	}
	status := req.Status
	if status == "" {
		status = "OPEN,CONFIRMED"
	}
	issues, err := backend.Issues(ctx, sonar.IssueQuery{Project: project.Key, Ref: ref, Severity: req.Severity, Rule: req.Rule, Statuses: status, InNewCodePeriod: req.NewCode})
	if err != nil {
		return nil, "", err
	}
	return issues, org.Name, nil
}

// Issue implements son_issue / `son issue <key>` (§18).
func (s Service) Issue(ctx context.Context, req IssueRequest) (domain.QueryIssue, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return domain.QueryIssue{}, "", err
	}
	projectKey := ""
	if candidate, _, err := resolveOrDiscoverProjectKey(req.Path, req.ProjectKey); err == nil {
		if project, err := backend.ResolveProject(ctx, candidate); err == nil {
			projectKey = project.Key
		}
	}
	issue, err := backend.Issue(ctx, projectKey, req.Key)
	if err != nil {
		return domain.QueryIssue{}, "", err
	}
	return issue, org.Name, nil
}

// SecurityRequest, SecurityIssueRequest, and HotspotRequest are the
// `son security` family's inputs (§19).
type SecurityRequest struct {
	Path, Org, ProjectKey, Branch, PR, Status string
	Issues, Hotspots, NewCode                 bool
}
type SecurityIssueRequest struct {
	Path, Org, ProjectKey, Key string
}
type HotspotRequest struct {
	Path, Org, Key string
}

// Security implements son_security / `son security` (§19). Neither
// --issues nor --hotspots given means both, per the spec's default.
func (s Service) Security(ctx context.Context, req SecurityRequest) (domain.SecurityResult, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return domain.SecurityResult{}, "", err
	}
	project, ref, err := resolveProjectAndRef(ctx, backend, req.Path, req.ProjectKey, req.Branch, req.PR)
	if err != nil {
		return domain.SecurityResult{}, "", err
	}
	includeIssues, includeHotspots := req.Issues, req.Hotspots
	if !includeIssues && !includeHotspots {
		includeIssues, includeHotspots = true, true
	}
	result := domain.SecurityResult{SchemaVersion: 1, Project: project.Key, Vulnerabilities: []domain.SecurityIssue{}, Hotspots: []domain.SecurityHotspot{}}
	if includeIssues {
		status := req.Status
		if status == "" {
			status = "OPEN,CONFIRMED"
		}
		vulnerabilities, err := backend.SecurityIssues(ctx, sonar.IssueQuery{Project: project.Key, Ref: ref, Statuses: status, InNewCodePeriod: req.NewCode})
		if err != nil {
			return domain.SecurityResult{}, "", err
		}
		result.Vulnerabilities = vulnerabilities
	}
	if includeHotspots {
		if capabilities, capErr := s.capabilitiesCached(ctx, backend, org.Name); capErr == nil && !capabilities.SecurityHotspots {
			return domain.SecurityResult{}, "", errs.NewCoded(errs.API, errs.CodeHotspotUnsupported, "security hotspots are not supported by this Sonar instance", "", nil)
		}
		hotspots, err := backend.Hotspots(ctx, sonar.IssueQuery{Project: project.Key, Ref: ref, InNewCodePeriod: req.NewCode})
		if err != nil {
			return domain.SecurityResult{}, "", err
		}
		result.Hotspots = hotspots
	}
	return result, org.Name, nil
}

// SecurityIssue implements `son security issue <key>`.
func (s Service) SecurityIssue(ctx context.Context, req SecurityIssueRequest) (domain.SecurityIssue, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return domain.SecurityIssue{}, "", err
	}
	projectKey := ""
	if candidate, _, err := resolveOrDiscoverProjectKey(req.Path, req.ProjectKey); err == nil {
		if project, err := backend.ResolveProject(ctx, candidate); err == nil {
			projectKey = project.Key
		}
	}
	issue, err := backend.SecurityIssue(ctx, projectKey, req.Key)
	if err != nil {
		return domain.SecurityIssue{}, "", err
	}
	return issue, org.Name, nil
}

// Hotspot implements `son hotspot <key>` via the real single-item endpoint.
func (s Service) Hotspot(ctx context.Context, req HotspotRequest) (domain.SecurityHotspot, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return domain.SecurityHotspot{}, "", err
	}
	hotspot, err := backend.Hotspot(ctx, req.Key)
	if err != nil {
		return domain.SecurityHotspot{}, "", err
	}
	return hotspot, org.Name, nil
}
