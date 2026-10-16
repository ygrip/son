package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/sonar"
)

// fakeBackend is a scriptable sonar.Backend double for query tests — no
// live Sonar instance required.
type fakeBackend struct {
	project     domain.Project
	projectErr  error
	ref         domain.Ref
	overview    domain.ProjectOverview
	issues      []domain.QueryIssue
	issue       domain.QueryIssue
	issueErr    error
	lastIssuesQ sonar.IssueQuery

	capabilities        domain.Capabilities
	securityIssues      []domain.SecurityIssue
	securityIssue       domain.SecurityIssue
	lastSecurityIssuesQ sonar.IssueQuery
	securityIssuesCalls int
	hotspots            []domain.SecurityHotspot
	hotspot             domain.SecurityHotspot
	lastHotspotsQ       sonar.IssueQuery

	profiles             []domain.QualityProfileSummary
	profileMetadata      domain.QualityProfileSummary
	profileMarker        string
	profileMetadataErr   error
	profileMetadataCalls int
	profileRules         []domain.RuleSummary
	profileRulesMarker   string
	profileRulesCalls    int
	lastProfileKey       string
	rule                 domain.Rule
	lastRuleProject      string
	ruleSearch           []domain.RuleSummary
}

func (f *fakeBackend) Capabilities(context.Context) (domain.Capabilities, error) {
	return f.capabilities, nil
}
func (f *fakeBackend) ResolveProject(context.Context, string) (domain.Project, error) {
	return f.project, f.projectErr
}
func (f *fakeBackend) ResolveRef(context.Context, string, string, string) (domain.Ref, error) {
	return f.ref, nil
}
func (f *fakeBackend) Overview(context.Context, string, domain.Ref) (domain.ProjectOverview, error) {
	return f.overview, nil
}
func (f *fakeBackend) Issues(_ context.Context, q sonar.IssueQuery) ([]domain.QueryIssue, error) {
	f.lastIssuesQ = q
	return f.issues, nil
}
func (f *fakeBackend) Issue(context.Context, string, string) (domain.QueryIssue, error) {
	return f.issue, f.issueErr
}
func (f *fakeBackend) SecurityIssues(_ context.Context, q sonar.IssueQuery) ([]domain.SecurityIssue, error) {
	f.lastSecurityIssuesQ = q
	f.securityIssuesCalls++
	return f.securityIssues, nil
}
func (f *fakeBackend) SecurityIssue(context.Context, string, string) (domain.SecurityIssue, error) {
	return f.securityIssue, nil
}
func (f *fakeBackend) Hotspots(_ context.Context, q sonar.IssueQuery) ([]domain.SecurityHotspot, error) {
	f.lastHotspotsQ = q
	return f.hotspots, nil
}
func (f *fakeBackend) Hotspot(context.Context, string) (domain.SecurityHotspot, error) {
	return f.hotspot, nil
}
func (f *fakeBackend) Profiles(context.Context) ([]domain.QualityProfileSummary, error) {
	return f.profiles, nil
}
func (f *fakeBackend) ProjectProfiles(context.Context, string) ([]domain.QualityProfileSummary, error) {
	return f.profiles, nil
}
func (f *fakeBackend) ProfileMetadata(_ context.Context, profileKey string) (domain.QualityProfileSummary, string, error) {
	f.lastProfileKey = profileKey
	f.profileMetadataCalls++
	return f.profileMetadata, f.profileMarker, f.profileMetadataErr
}
func (f *fakeBackend) ProfileRules(_ context.Context, profileKey string) ([]domain.RuleSummary, string, error) {
	f.lastProfileKey = profileKey
	f.profileRulesCalls++
	return f.profileRules, f.profileRulesMarker, nil
}
func (f *fakeBackend) Rule(_ context.Context, ruleKey, projectKey string) (domain.Rule, error) {
	f.lastRuleProject = projectKey
	return f.rule, nil
}
func (f *fakeBackend) RuleSearch(context.Context, string, string) ([]domain.RuleSummary, error) {
	return f.ruleSearch, nil
}

func fakeQueryService(t *testing.T, backend *fakeBackend) Service {
	t.Helper()
	file := orgconfig.File{
		Version:    1,
		DefaultOrg: "work",
		Orgs: map[string]orgconfig.OrgEntry{
			"work": {Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "plain", Value: "token"}},
		},
	}
	return Service{
		Source:  fakeOrgSource{file: file},
		Backend: func(domain.OrgContext, string) (sonar.Backend, error) { return backend, nil },
	}
}

func TestOverviewResolvesThroughBackend(t *testing.T) {
	backend := &fakeBackend{
		project:  domain.Project{Key: "proj", Name: "Project"},
		overview: domain.ProjectOverview{SchemaVersion: 1, Project: "proj", QualityGate: "OK"},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	result, org, err := svc.Overview(context.Background(), OverviewRequest{Path: root})
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if org != "work" || result.QualityGate != "OK" || result.Org != "work" {
		t.Fatalf("result=%#v org=%q", result, org)
	}
}

func TestOverviewResolvesProjectKeyViaDiscovery(t *testing.T) {
	// No --project, no SONAR_PROJECT_KEY, no sonar-project.properties:
	// discovery (pom.xml/settings.gradle/directory name) supplies a
	// candidate instead of failing outright.
	root := t.TempDir()
	backend := &fakeBackend{
		project:  domain.Project{Key: filepath.Base(root)},
		overview: domain.ProjectOverview{SchemaVersion: 1, Project: filepath.Base(root), QualityGate: "OK"},
	}
	svc := fakeQueryService(t, backend)

	result, _, err := svc.Overview(context.Background(), OverviewRequest{Path: root})
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if result.QualityGate != "OK" {
		t.Fatalf("result=%#v", result)
	}
}

func TestOverviewPropagatesDiscoveredProjectResolutionError(t *testing.T) {
	// The discovered candidate (directory name) doesn't match a real Sonar
	// project: the backend's rejection must be wrapped with
	// discovery-aware remediation, not surfaced as a bare lookup failure.
	backend := &fakeBackend{projectErr: errs.New(errs.Config, "project not found", "", nil)}
	svc := fakeQueryService(t, backend)

	_, _, err := svc.Overview(context.Background(), OverviewRequest{Path: t.TempDir()})
	if err == nil {
		t.Fatalf("Overview succeeded despite backend rejecting the discovered project, want error")
	}
	if !strings.Contains(err.Error(), "could not discover Sonar project") {
		t.Fatalf("error = %v, want discovery-aware wrapping", err)
	}
}

func TestOverviewPropagatesProjectKeyResolutionError(t *testing.T) {
	// Path == "" means no filesystem context (e.g. an MCP call with no
	// Path): discovery has nothing to read, so the original
	// "project key is required" error must still surface unchanged.
	svc := fakeQueryService(t, &fakeBackend{})
	_, _, err := svc.Overview(context.Background(), OverviewRequest{})
	if err == nil {
		t.Fatalf("Overview succeeded with no project key resolvable, want error")
	}
}

func TestOverviewRejectsBranchAndPRTogether(t *testing.T) {
	svc := fakeQueryService(t, &fakeBackend{})
	root := t.TempDir()
	withProjectProperties(t, root)

	_, _, err := svc.Overview(context.Background(), OverviewRequest{Path: root, Branch: "main", PR: "42"})
	if err == nil {
		t.Fatalf("Overview succeeded with both --branch and --pr set, want error")
	}
}

func TestIssuesPassesFiltersToBackend(t *testing.T) {
	backend := &fakeBackend{
		project: domain.Project{Key: "proj"},
		issues:  []domain.QueryIssue{{Key: "k1"}},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	issues, org, err := svc.Issues(context.Background(), IssuesRequest{Path: root, Severity: "high", Rule: "go:S1", Status: "open, confirmed", NewCode: true})
	if err != nil {
		t.Fatalf("Issues: %v", err)
	}
	if len(issues) != 1 || org != "work" {
		t.Fatalf("issues=%#v org=%q", issues, org)
	}
	if backend.lastIssuesQ.Severity != "high" || backend.lastIssuesQ.Rule != "go:S1" || backend.lastIssuesQ.Statuses != "open, confirmed" || backend.lastIssuesQ.Project != "proj" || !backend.lastIssuesQ.InNewCodePeriod {
		t.Fatalf("lastIssuesQ=%#v", backend.lastIssuesQ)
	}
}

func TestIssuesDefaultsStatusToOpenAndConfirmed(t *testing.T) {
	backend := &fakeBackend{project: domain.Project{Key: "proj"}}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	if _, _, err := svc.Issues(context.Background(), IssuesRequest{Path: root}); err != nil {
		t.Fatalf("Issues: %v", err)
	}
	if backend.lastIssuesQ.Statuses != "OPEN,CONFIRMED" {
		t.Fatalf("statuses = %q, want OPEN,CONFIRMED", backend.lastIssuesQ.Statuses)
	}
}

func TestIssuesRejectsBranchAndPRTogether(t *testing.T) {
	svc := fakeQueryService(t, &fakeBackend{})
	root := t.TempDir()
	withProjectProperties(t, root)

	_, _, err := svc.Issues(context.Background(), IssuesRequest{Path: root, Branch: "main", PR: "42"})
	if err == nil {
		t.Fatalf("Issues succeeded with both --branch and --pr set, want error")
	}
}

func TestIssueReturnsBackendResult(t *testing.T) {
	backend := &fakeBackend{issue: domain.QueryIssue{Key: "AZ1", Message: "bad"}}
	svc := fakeQueryService(t, backend)

	issue, org, err := svc.Issue(context.Background(), IssueRequest{Key: "AZ1"})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if issue.Key != "AZ1" || org != "work" {
		t.Fatalf("issue=%#v org=%q", issue, org)
	}
}

func TestIssueUsesDiscoveredProjectKeyWhenAvailable(t *testing.T) {
	// Project is optional for son_issue, but when a repo root is available
	// and no explicit --project is given, a discovered candidate should
	// still be tried against the backend.
	root := t.TempDir()
	backend := &fakeBackend{project: domain.Project{Key: filepath.Base(root)}, issue: domain.QueryIssue{Key: "AZ1"}}
	svc := fakeQueryService(t, backend)

	issue, _, err := svc.Issue(context.Background(), IssueRequest{Path: root, Key: "AZ1"})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if issue.Key != "AZ1" {
		t.Fatalf("issue=%#v", issue)
	}
}

func TestIssueSilentlySkipsWhenDiscoveredProjectDoesNotResolve(t *testing.T) {
	// Project stays genuinely optional: if the discovered candidate fails
	// backend resolution, Issue must proceed with an empty project key
	// exactly like today, not surface an error.
	backend := &fakeBackend{projectErr: errs.New(errs.Config, "not found", "", nil), issue: domain.QueryIssue{Key: "AZ1"}}
	svc := fakeQueryService(t, backend)

	issue, _, err := svc.Issue(context.Background(), IssueRequest{Path: t.TempDir(), Key: "AZ1"})
	if err != nil {
		t.Fatalf("Issue: %v (should silently skip an unresolvable discovered project)", err)
	}
	if issue.Key != "AZ1" {
		t.Fatalf("issue=%#v", issue)
	}
}

func TestIssueOrgNotFoundIsPropagated(t *testing.T) {
	svc := fakeQueryService(t, &fakeBackend{})
	_, _, err := svc.Issue(context.Background(), IssueRequest{Org: "ghost", Key: "AZ1"})
	if errs.CodeOf(err) != errs.CodeOrgNotFound {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeOrgNotFound)
	}
}

func TestSecurityDefaultsToBothIssuesAndHotspots(t *testing.T) {
	backend := &fakeBackend{
		project:        domain.Project{Key: "proj"},
		capabilities:   domain.Capabilities{SecurityHotspots: true},
		securityIssues: []domain.SecurityIssue{{Key: "v1"}},
		hotspots:       []domain.SecurityHotspot{{Key: "h1"}},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	result, org, err := svc.Security(context.Background(), SecurityRequest{Path: root})
	if err != nil {
		t.Fatalf("Security: %v", err)
	}
	if org != "work" || len(result.Vulnerabilities) != 1 || len(result.Hotspots) != 1 {
		t.Fatalf("result = %#v", result)
	}
}

func TestSecurityNewCodeFilterPassesToBothBackendCalls(t *testing.T) {
	backend := &fakeBackend{
		project:        domain.Project{Key: "proj"},
		capabilities:   domain.Capabilities{SecurityHotspots: true},
		securityIssues: []domain.SecurityIssue{{Key: "v1"}},
		hotspots:       []domain.SecurityHotspot{{Key: "h1"}},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	if _, _, err := svc.Security(context.Background(), SecurityRequest{Path: root, NewCode: true}); err != nil {
		t.Fatalf("Security: %v", err)
	}
	if !backend.lastSecurityIssuesQ.InNewCodePeriod || !backend.lastHotspotsQ.InNewCodePeriod {
		t.Fatalf("lastSecurityIssuesQ=%#v lastHotspotsQ=%#v, want InNewCodePeriod true on both", backend.lastSecurityIssuesQ, backend.lastHotspotsQ)
	}
}

func TestSecurityIssuesOnlySkipsHotspots(t *testing.T) {
	backend := &fakeBackend{
		project:        domain.Project{Key: "proj"},
		capabilities:   domain.Capabilities{SecurityHotspots: true},
		securityIssues: []domain.SecurityIssue{{Key: "v1"}},
		hotspots:       []domain.SecurityHotspot{{Key: "h1"}},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	result, _, err := svc.Security(context.Background(), SecurityRequest{Path: root, Issues: true})
	if err != nil {
		t.Fatalf("Security: %v", err)
	}
	if len(result.Vulnerabilities) != 1 || len(result.Hotspots) != 0 {
		t.Fatalf("result = %#v, want hotspots not fetched", result)
	}
}

func TestSecurityDefaultsStatusToOpenAndConfirmed(t *testing.T) {
	backend := &fakeBackend{project: domain.Project{Key: "proj"}}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	if _, _, err := svc.Security(context.Background(), SecurityRequest{Path: root, Issues: true}); err != nil {
		t.Fatalf("Security: %v", err)
	}
	if backend.lastSecurityIssuesQ.Statuses != "OPEN,CONFIRMED" {
		t.Fatalf("statuses = %q, want OPEN,CONFIRMED", backend.lastSecurityIssuesQ.Statuses)
	}
}

func TestSecurityStatusFlagOverridesDefault(t *testing.T) {
	backend := &fakeBackend{project: domain.Project{Key: "proj"}}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	if _, _, err := svc.Security(context.Background(), SecurityRequest{Path: root, Issues: true, Status: "accepted,fixed"}); err != nil {
		t.Fatalf("Security: %v", err)
	}
	if backend.lastSecurityIssuesQ.Statuses != "accepted,fixed" {
		t.Fatalf("statuses = %q, want accepted,fixed", backend.lastSecurityIssuesQ.Statuses)
	}
}

func TestSecurityHotspotsOnlyNeverQueriesIssueStatus(t *testing.T) {
	backend := &fakeBackend{
		project:      domain.Project{Key: "proj"},
		capabilities: domain.Capabilities{SecurityHotspots: true},
		hotspots:     []domain.SecurityHotspot{{Key: "h1"}},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	result, _, err := svc.Security(context.Background(), SecurityRequest{Path: root, Hotspots: true})
	if err != nil {
		t.Fatalf("Security: %v", err)
	}
	if backend.securityIssuesCalls != 0 {
		t.Fatalf("securityIssuesCalls = %d, want 0 (hotspots-only must not fetch vulnerabilities)", backend.securityIssuesCalls)
	}
	if len(result.Vulnerabilities) != 0 || len(result.Hotspots) != 1 {
		t.Fatalf("result = %#v", result)
	}
}

func TestSecurityHotspotsUnsupportedShortCircuits(t *testing.T) {
	backend := &fakeBackend{
		project:      domain.Project{Key: "proj"},
		capabilities: domain.Capabilities{SecurityHotspots: false},
		hotspots:     []domain.SecurityHotspot{{Key: "should-not-be-returned"}},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	_, _, err := svc.Security(context.Background(), SecurityRequest{Path: root, Hotspots: true})
	if errs.CodeOf(err) != errs.CodeHotspotUnsupported {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeHotspotUnsupported)
	}
}

func TestSecurityIssueAndHotspotSingleGet(t *testing.T) {
	backend := &fakeBackend{
		securityIssue: domain.SecurityIssue{Key: "v1", Message: "bad"},
		hotspot:       domain.SecurityHotspot{Key: "h1", Message: "risky"},
	}
	svc := fakeQueryService(t, backend)

	issue, org, err := svc.SecurityIssue(context.Background(), SecurityIssueRequest{Key: "v1"})
	if err != nil || issue.Key != "v1" || org != "work" {
		t.Fatalf("SecurityIssue = %#v, %q, err=%v", issue, org, err)
	}
	hotspot, org, err := svc.Hotspot(context.Background(), HotspotRequest{Key: "h1"})
	if err != nil || hotspot.Key != "h1" || org != "work" {
		t.Fatalf("Hotspot = %#v, %q, err=%v", hotspot, org, err)
	}
}
