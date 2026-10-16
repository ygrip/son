package app

import (
	"context"
	"path/filepath"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

// ProfileListRequest, ProjectProfilesRequest, ProfileExportRequest,
// ProfileRulesRequest, RuleRequest, and RuleSearchRequest are the
// `son profile`/`son rule` family's inputs (§20-22).
type ProfileListRequest struct {
	Path, Org string
}
type ProjectProfilesRequest struct {
	Path, Org, ProjectKey string
}
type ProfileExportRequest struct {
	Path, Org, ProjectKey, Language string
}
type ProfileRulesRequest struct {
	Path, Org, ProfileKey string
	NoCache               bool
}
type RuleRequest struct {
	Path, Org, ProjectKey, RuleKey string
}
type RuleSearchRequest struct {
	Path, Org, Query, Language string
}

// ProfileList implements son_profiles / `son profile list` (§20).
func (s Service) ProfileList(ctx context.Context, req ProfileListRequest) ([]domain.QualityProfileSummary, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return nil, "", err
	}
	profiles, err := backend.Profiles(ctx)
	if err != nil {
		return nil, "", err
	}
	return profiles, org.Name, nil
}

// ProjectProfiles implements son_project_profiles / `son profile project`.
func (s Service) ProjectProfiles(ctx context.Context, req ProjectProfilesRequest) ([]domain.QualityProfileSummary, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return nil, "", err
	}
	key, discovered, err := resolveOrDiscoverProjectKey(req.Path, req.ProjectKey)
	if err != nil {
		return nil, "", err
	}
	project, err := backend.ResolveProject(ctx, key)
	if err != nil {
		if discovered {
			return nil, "", errs.New(errs.Config, "could not discover Sonar project from directory "+filepath.Base(req.Path), "Pass --project, set SONAR_PROJECT_KEY, add sonar.projectKey to root sonar-project.properties, or ensure pom.xml/settings.gradle/directory name matches an existing Sonar project.", err)
		}
		return nil, "", err
	}
	profiles, err := backend.ProjectProfiles(ctx, project.Key)
	if err != nil {
		return nil, "", err
	}
	return profiles, org.Name, nil
}

// ProfileExport implements `son profile export` (§20): the project's
// profiles, optionally filtered to one language.
func (s Service) ProfileExport(ctx context.Context, req ProfileExportRequest) (domain.ProfileExport, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return domain.ProfileExport{}, "", err
	}
	key, discovered, err := resolveOrDiscoverProjectKey(req.Path, req.ProjectKey)
	if err != nil {
		return domain.ProfileExport{}, "", err
	}
	project, err := backend.ResolveProject(ctx, key)
	if err != nil {
		if discovered {
			return domain.ProfileExport{}, "", errs.New(errs.Config, "could not discover Sonar project from directory "+filepath.Base(req.Path), "Pass --project, set SONAR_PROJECT_KEY, add sonar.projectKey to root sonar-project.properties, or ensure pom.xml/settings.gradle/directory name matches an existing Sonar project.", err)
		}
		return domain.ProfileExport{}, "", err
	}
	profiles, err := backend.ProjectProfiles(ctx, project.Key)
	if err != nil {
		return domain.ProfileExport{}, "", err
	}
	if req.Language != "" {
		filtered := make([]domain.QualityProfileSummary, 0, len(profiles))
		for _, profile := range profiles {
			if profile.Language == req.Language {
				filtered = append(filtered, profile)
			}
		}
		profiles = filtered
	}
	return domain.ProfileExport{SchemaVersion: 1, Project: project.Key, Org: org.Name, Profiles: profiles}, org.Name, nil
}

// ProfileRules implements son_profile_rules — step 2 of the progressive
// agent retrieval flow (§22).
func (s Service) ProfileRules(ctx context.Context, req ProfileRulesRequest) ([]domain.RuleSummary, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return nil, "", err
	}
	if !cacheDisabled(req.NoCache) {
		if rules, ok := s.profileRulesCached(ctx, backend, org.Name, req.ProfileKey); ok {
			return rules, org.Name, nil
		}
	}
	rules, marker, err := backend.ProfileRules(ctx, req.ProfileKey)
	if err != nil {
		return nil, "", err
	}
	if !cacheDisabled(req.NoCache) {
		s.putProfileRulesCache(org.Name, req.ProfileKey, rules, marker)
	}
	return rules, org.Name, nil
}

// Rule implements son_rule / `son rule get` (§21, §26).
func (s Service) Rule(ctx context.Context, req RuleRequest) (domain.Rule, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return domain.Rule{}, "", err
	}
	projectKey := ""
	if candidate, _, err := resolveOrDiscoverProjectKey(req.Path, req.ProjectKey); err == nil {
		if project, err := backend.ResolveProject(ctx, candidate); err == nil {
			projectKey = project.Key
		}
	}
	rule, err := backend.Rule(ctx, req.RuleKey, projectKey)
	if err != nil {
		return domain.Rule{}, "", err
	}
	return rule, org.Name, nil
}

// RuleSearch implements son_rule_search / `son rule search` (§21).
func (s Service) RuleSearch(ctx context.Context, req RuleSearchRequest) ([]domain.RuleSummary, string, error) {
	backend, org, err := s.resolveBackend(ctx, req.Path, req.Org)
	if err != nil {
		return nil, "", err
	}
	rules, err := backend.RuleSearch(ctx, req.Query, req.Language)
	if err != nil {
		return nil, "", err
	}
	return rules, org.Name, nil
}
