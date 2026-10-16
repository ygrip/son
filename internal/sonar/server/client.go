// Package server is the SonarQube Server sonar.Backend adapter. It has no
// endpoint logic of its own — every query is implemented once in
// internal/sonar (shared with internal/sonar/cloud) since the two
// providers' query APIs are identical; the only Server/Cloud difference
// (the Cloud "organization" query parameter) is handled transparently by
// internal/sonar/transport.
package server

import (
	"context"
	"net/url"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/sonar"
	"github.com/ygrip/son/internal/sonar/transport"
)

// Adapter implements sonar.Backend against a SonarQube Server instance.
type Adapter struct {
	t   *transport.Transport
	org domain.OrgContext
}

var _ sonar.Backend = (*Adapter)(nil)

// New builds an Adapter. base is org.URL already parsed by the caller
// (internal/app.newBackend), so a malformed URL is reported once, before
// any adapter is constructed.
func New(base *url.URL, token string, org domain.OrgContext) *Adapter {
	return &Adapter{t: transport.New(base, token, domain.ProviderServer, ""), org: org}
}

func (a *Adapter) Capabilities(ctx context.Context) (domain.Capabilities, error) {
	return sonar.ProbeCapabilities(ctx, a.t, domain.ProviderServer, "")
}
func (a *Adapter) ResolveProject(ctx context.Context, key string) (domain.Project, error) {
	return sonar.FetchProject(ctx, a.t, key)
}
func (a *Adapter) ResolveRef(_ context.Context, _, branch, pr string) (domain.Ref, error) {
	return sonar.FetchRef(branch, pr), nil
}
func (a *Adapter) Overview(ctx context.Context, project string, ref domain.Ref) (domain.ProjectOverview, error) {
	return sonar.FetchOverview(ctx, a.t, project, ref)
}
func (a *Adapter) Issues(ctx context.Context, q sonar.IssueQuery) ([]domain.QueryIssue, error) {
	return sonar.FetchIssues(ctx, a.t, q)
}
func (a *Adapter) Issue(ctx context.Context, project, key string) (domain.QueryIssue, error) {
	return sonar.FetchIssue(ctx, a.t, project, key)
}
func (a *Adapter) SecurityIssues(ctx context.Context, q sonar.IssueQuery) ([]domain.SecurityIssue, error) {
	return sonar.FetchSecurityIssues(ctx, a.t, q)
}
func (a *Adapter) SecurityIssue(ctx context.Context, project, key string) (domain.SecurityIssue, error) {
	return sonar.FetchSecurityIssue(ctx, a.t, project, key)
}
func (a *Adapter) Hotspots(ctx context.Context, q sonar.IssueQuery) ([]domain.SecurityHotspot, error) {
	return sonar.FetchHotspots(ctx, a.t, q)
}
func (a *Adapter) Hotspot(ctx context.Context, key string) (domain.SecurityHotspot, error) {
	return sonar.FetchHotspot(ctx, a.t, key)
}
func (a *Adapter) Profiles(ctx context.Context) ([]domain.QualityProfileSummary, error) {
	return sonar.FetchProfiles(ctx, a.t)
}
func (a *Adapter) ProjectProfiles(ctx context.Context, project string) ([]domain.QualityProfileSummary, error) {
	return sonar.FetchProjectProfiles(ctx, a.t, project)
}
func (a *Adapter) ProfileMetadata(ctx context.Context, profileKey string) (domain.QualityProfileSummary, string, error) {
	return sonar.FetchProfileMetadata(ctx, a.t, profileKey)
}
func (a *Adapter) ProfileRules(ctx context.Context, profileKey string) ([]domain.RuleSummary, string, error) {
	return sonar.FetchProfileRules(ctx, a.t, profileKey)
}
func (a *Adapter) Rule(ctx context.Context, ruleKey, project string) (domain.Rule, error) {
	return sonar.FetchRule(ctx, a.t, ruleKey, project)
}
func (a *Adapter) RuleSearch(ctx context.Context, query, language string) ([]domain.RuleSummary, error) {
	return sonar.RuleSearch(ctx, a.t, query, language)
}
