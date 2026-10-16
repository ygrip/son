package sonar

import (
	"context"

	"github.com/ygrip/son/internal/domain"
)

// IssueQuery is a shared filter set for issue/security-issue/hotspot
// listing across the Server and Cloud adapters.
type IssueQuery struct {
	Project         string
	Ref             domain.Ref
	Severity        string
	Rule            string
	Statuses        string
	Types           []string // e.g. []string{"VULNERABILITY"} to scope to security issues
	InNewCodePeriod bool
}

// Backend is Son's stable, provider-agnostic query surface (§14). Server
// and Cloud implementations live in internal/sonar/server and
// internal/sonar/cloud; internal/app.newBackend picks the right one per
// domain.OrgContext.Provider. Callers never see raw Sonar JSON.
type Backend interface {
	Capabilities(ctx context.Context) (domain.Capabilities, error)
	ResolveProject(ctx context.Context, key string) (domain.Project, error)
	ResolveRef(ctx context.Context, project, branch, pr string) (domain.Ref, error)

	Overview(ctx context.Context, project string, ref domain.Ref) (domain.ProjectOverview, error)

	Issues(ctx context.Context, q IssueQuery) ([]domain.QueryIssue, error)
	Issue(ctx context.Context, project, key string) (domain.QueryIssue, error)

	SecurityIssues(ctx context.Context, q IssueQuery) ([]domain.SecurityIssue, error)
	SecurityIssue(ctx context.Context, project, key string) (domain.SecurityIssue, error)
	Hotspots(ctx context.Context, q IssueQuery) ([]domain.SecurityHotspot, error)
	Hotspot(ctx context.Context, key string) (domain.SecurityHotspot, error)

	Profiles(ctx context.Context) ([]domain.QualityProfileSummary, error)
	ProjectProfiles(ctx context.Context, project string) ([]domain.QualityProfileSummary, error)
	ProfileMetadata(ctx context.Context, profileKey string) (domain.QualityProfileSummary, string, error)
	ProfileRules(ctx context.Context, profileKey string) ([]domain.RuleSummary, string, error)

	Rule(ctx context.Context, ruleKey, project string) (domain.Rule, error)
	RuleSearch(ctx context.Context, query, language string) ([]domain.RuleSummary, error)
}
