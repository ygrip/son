package mcpserver

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

type Server struct {
	service app.Service
}

type ScanInput struct {
	Path         string `json:"path" jsonschema:"absolute repository path"`
	Target       string `json:"target,omitempty"`
	PR           string `json:"pr,omitempty" jsonschema:"pull request key/number; requires target"`
	ProjectKey   string `json:"projectKey,omitempty"`
	Organization string `json:"organization,omitempty"`
	Provider     string `json:"provider,omitempty"`
	Org          string `json:"org,omitempty" jsonschema:"named organization from global config (son org list)"`
	StrictLines  bool   `json:"strictLines,omitempty"`
	NoBuild      bool   `json:"noBuild,omitempty"`
	CETimeout    string `json:"ceTimeout,omitempty" jsonschema:"how long to wait for the Sonar Compute Engine task, e.g. '10m' (default 5m)"`
}
type DoctorInput struct {
	Path         string `json:"path" jsonschema:"absolute repository path"`
	Target       string `json:"target,omitempty"`
	PR           string `json:"pr,omitempty" jsonschema:"pull request key/number; requires target"`
	ProjectKey   string `json:"projectKey,omitempty"`
	Organization string `json:"organization,omitempty"`
	Provider     string `json:"provider,omitempty"`
	Org          string `json:"org,omitempty" jsonschema:"named organization from global config (son org list)"`
}
type DiffInput struct {
	Path   string `json:"path" jsonschema:"absolute repository path"`
	Target string `json:"target,omitempty"`
}

// refInput is embedded by every query tool that resolves a project against
// an optional branch or PR — path is optional (an agent can supply
// projectKey/org directly with no filesystem context at all).
type refInput struct {
	Path       string `json:"path,omitempty" jsonschema:"absolute repository path; resolves projectKey and organization when omitted"`
	Org        string `json:"org,omitempty" jsonschema:"named organization from global config (son org list)"`
	ProjectKey string `json:"projectKey,omitempty" jsonschema:"Sonar project key, if not resolvable from path"`
}

type OverviewInput struct {
	refInput
	Branch string `json:"branch,omitempty"`
	PR     string `json:"pr,omitempty" jsonschema:"pull request key/number"`
}
type IssuesInput struct {
	refInput
	Branch   string `json:"branch,omitempty"`
	PR       string `json:"pr,omitempty" jsonschema:"pull request key/number"`
	Severity string `json:"severity,omitempty"`
	Rule     string `json:"rule,omitempty" jsonschema:"filter to one rule key"`
	Status   string `json:"status,omitempty" jsonschema:"comma-separated Sonar issue statuses (OPEN, CONFIRMED, FALSE_POSITIVE, ACCEPTED, FIXED); default OPEN,CONFIRMED"`
	NewCode  bool   `json:"newCode,omitempty" jsonschema:"only return issues in Sonar's new code period"`
}
type IssueInput struct {
	refInput
	Key string `json:"key" jsonschema:"issue key"`
}
type SecurityInput struct {
	refInput
	Branch   string `json:"branch,omitempty"`
	PR       string `json:"pr,omitempty" jsonschema:"pull request key/number"`
	Issues   bool   `json:"issues,omitempty" jsonschema:"return only vulnerabilities, not hotspots"`
	Hotspots bool   `json:"hotspots,omitempty" jsonschema:"return only hotspots, not vulnerabilities"`
	Status   string `json:"status,omitempty" jsonschema:"comma-separated Sonar issue statuses for vulnerabilities (OPEN, CONFIRMED, FALSE_POSITIVE, ACCEPTED, FIXED); default OPEN,CONFIRMED"`
	NewCode  bool   `json:"newCode,omitempty" jsonschema:"only return vulnerabilities/hotspots in Sonar's new code period"`
}
type SecurityIssueInput struct {
	refInput
	Key string `json:"key" jsonschema:"vulnerability issue key"`
}
type HotspotsInput struct {
	refInput
	Branch  string `json:"branch,omitempty"`
	PR      string `json:"pr,omitempty" jsonschema:"pull request key/number"`
	NewCode bool   `json:"newCode,omitempty" jsonschema:"only return hotspots in Sonar's new code period"`
}
type HotspotInput struct {
	refInput
	Key string `json:"key" jsonschema:"hotspot key"`
}
type ProfilesInput struct {
	refInput
}
type ProjectProfilesInput struct {
	refInput
}
type ProfileRulesInput struct {
	refInput
	ProfileKey string `json:"profileKey" jsonschema:"quality profile key, from son_profiles/son_project_profiles"`
	NoCache    bool   `json:"noCache,omitempty" jsonschema:"bypass the on-disk profile-rules cache"`
}
type RuleInput struct {
	refInput
	RuleKey string `json:"ruleKey" jsonschema:"rule key, e.g. from son_scan/son_issues/son_profile_rules"`
}
type RuleSearchInput struct {
	refInput
	Query    string `json:"query" jsonschema:"free-text rule search query"`
	Language string `json:"language,omitempty"`
}

// The go-sdk requires every tool's inferred output schema to have type
// "object" at the top level — a bare slice produces an array schema and
// mcp.AddTool panics at registration. These wrap list results in a
// one-field object so son_issues/son_profiles/son_project_profiles/
// son_profile_rules/son_rule_search register successfully; the CLI/--json
// contract in internal/app and internal/report is unaffected.
type IssuesResult struct {
	Issues []domain.QueryIssue `json:"issues"`
}
type ProfileSummariesResult struct {
	Profiles []domain.QualityProfileSummary `json:"profiles"`
}
type RuleSummariesResult struct {
	Rules []domain.RuleSummary `json:"rules"`
}

func Run(ctx context.Context, service app.Service) error {
	server := &Server{service: service}
	mcpServer := registerTools(server)
	return mcpServer.Run(ctx, &mcp.StdioTransport{})
}

// registerTools builds the mcp.Server and registers every son_* tool. It is
// split out of Run so tests can exercise registration (mcp.AddTool panics
// at registration time if a handler's output type doesn't produce an
// object-shaped JSON schema — see internal/mcp/server_test.go's
// TestRegisterToolsDoesNotPanic) without needing a live stdio transport.
func registerTools(server *Server) *mcp.Server {
	instructions := "Pass an absolute repository path to resolve projectKey and organization.\n" +
		"Scope queries with pr or branch; use newCode for issues introduced in that scope.\n" +
		"Use son_overview for the quality gate and coverage, son_issues for findings, and son_rule for rule detail.\n" +
		"Sonar data refreshes only after CI analysis completes."
	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "son"}, &mcp.ServerOptions{Instructions: instructions})
	mcpServer.AddReceivingMiddleware(piCompatMiddleware)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_diff", Description: "Compute merge-base-aware local added ranges without Sonar."}, server.diff)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_doctor", Description: "Check Son repository, configuration, provider, and runner readiness."}, server.doctor)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_scan", Description: "Run Son local diff analysis and return structured result."}, server.scan)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_overview", Description: "Get the Sonar quality gate, overall metrics, and new-code coverage and issues; scope with pr or branch."}, server.overview)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_issues", Description: "List Sonar issues for a project, optionally filtered by severity, rule, status, branch, or PR; use newCode: true for issues introduced by the selected PR or branch."}, server.issues)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_issue", Description: "Get one Sonar issue's full detail by key."}, server.issue)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_security", Description: "List a Sonar project's security vulnerabilities and hotspots, optionally filtered by vulnerability status."}, server.security)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_security_issue", Description: "Get one Sonar security vulnerability's full detail by key."}, server.securityIssue)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_hotspots", Description: "List a Sonar project's security hotspots."}, server.hotspots)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_hotspot", Description: "Get one Sonar security hotspot's full detail by key."}, server.hotspot)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_profiles", Description: "List all quality profiles available on the resolved Sonar org."}, server.profiles)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_project_profiles", Description: "List the quality profiles assigned to a Sonar project."}, server.projectProfiles)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_profile_rules", Description: "List a quality profile's active rules — step 2 after son_project_profiles in the progressive rule-detail retrieval flow."}, server.profileRules)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_rule", Description: "Fetch effective rule detail (severity/params merged with the project's active profile) for a key reported by son_scan/son_issues/son_profile_rules."}, server.rule)
	mcp.AddTool(mcpServer, &mcp.Tool{Name: "son_rule_search", Description: "Search Sonar's rule catalog by free text and language."}, server.ruleSearch)
	return mcpServer
}

func (s *Server) diff(ctx context.Context, _ *mcp.CallToolRequest, input DiffInput) (*mcp.CallToolResult, domain.DiffResult, error) {
	path, err := s.allowed(input.Path)
	if err != nil {
		return diffToolError(err)
	}
	result, err := s.service.Diff(ctx, app.DiffRequest{Path: path, Target: input.Target})
	if err != nil {
		return diffToolError(err)
	}
	return nil, result, nil
}
func (s *Server) doctor(ctx context.Context, _ *mcp.CallToolRequest, input DoctorInput) (*mcp.CallToolResult, domain.DoctorResult, error) {
	path, err := s.allowed(input.Path)
	if err != nil {
		return toolError(err), domain.DoctorResult{Checks: []domain.DoctorCheck{}}, nil
	}
	result := s.service.Doctor(ctx, app.DoctorRequest{Path: path, Config: config.Request{Target: input.Target, PullRequest: input.PR, ProjectKey: input.ProjectKey, Organization: input.Organization, Provider: input.Provider, Org: input.Org}})
	return nil, result, nil
}
func (s *Server) scan(ctx context.Context, _ *mcp.CallToolRequest, input ScanInput) (*mcp.CallToolResult, domain.ScanResult, error) {
	path, err := s.allowed(input.Path)
	if err != nil {
		return scanToolError(err)
	}
	result, err := s.service.Scan(ctx, app.ScanRequest{Path: path, Config: config.Request{Target: input.Target, PullRequest: input.PR, ProjectKey: input.ProjectKey, Organization: input.Organization, Provider: input.Provider, Org: input.Org, StrictLines: input.StrictLines, NoBuild: input.NoBuild, CETimeout: input.CETimeout}})
	if err != nil {
		return scanToolError(err)
	}
	return nil, result, nil
}

func (s *Server) overview(ctx context.Context, _ *mcp.CallToolRequest, input OverviewInput) (*mcp.CallToolResult, domain.ProjectOverview, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return toolError(err), domain.ProjectOverview{}, nil
	}
	result, _, err := s.service.Overview(ctx, app.OverviewRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey, Branch: input.Branch, PR: input.PR})
	if err != nil {
		return toolError(err), domain.ProjectOverview{}, nil
	}
	return nil, result, nil
}
func (s *Server) issues(ctx context.Context, _ *mcp.CallToolRequest, input IssuesInput) (*mcp.CallToolResult, IssuesResult, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return issuesToolError(err)
	}
	result, _, err := s.service.Issues(ctx, app.IssuesRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey, Branch: input.Branch, PR: input.PR, Severity: input.Severity, Rule: input.Rule, Status: input.Status, NewCode: input.NewCode})
	if err != nil {
		return issuesToolError(err)
	}
	return nil, IssuesResult{Issues: result}, nil
}
func (s *Server) issue(ctx context.Context, _ *mcp.CallToolRequest, input IssueInput) (*mcp.CallToolResult, domain.QueryIssue, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return toolError(err), domain.QueryIssue{}, nil
	}
	result, _, err := s.service.Issue(ctx, app.IssueRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey, Key: input.Key})
	if err != nil {
		return toolError(err), domain.QueryIssue{}, nil
	}
	return nil, result, nil
}
func (s *Server) security(ctx context.Context, _ *mcp.CallToolRequest, input SecurityInput) (*mcp.CallToolResult, domain.SecurityResult, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return securityToolError(err)
	}
	result, _, err := s.service.Security(ctx, app.SecurityRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey, Branch: input.Branch, PR: input.PR, Issues: input.Issues, Hotspots: input.Hotspots, Status: input.Status, NewCode: input.NewCode})
	if err != nil {
		return securityToolError(err)
	}
	return nil, result, nil
}
func (s *Server) securityIssue(ctx context.Context, _ *mcp.CallToolRequest, input SecurityIssueInput) (*mcp.CallToolResult, domain.SecurityIssue, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return toolError(err), domain.SecurityIssue{}, nil
	}
	result, _, err := s.service.SecurityIssue(ctx, app.SecurityIssueRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey, Key: input.Key})
	if err != nil {
		return toolError(err), domain.SecurityIssue{}, nil
	}
	return nil, result, nil
}
func (s *Server) hotspots(ctx context.Context, _ *mcp.CallToolRequest, input HotspotsInput) (*mcp.CallToolResult, domain.SecurityResult, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return securityToolError(err)
	}
	result, _, err := s.service.Security(ctx, app.SecurityRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey, Branch: input.Branch, PR: input.PR, Hotspots: true, NewCode: input.NewCode})
	if err != nil {
		return securityToolError(err)
	}
	return nil, result, nil
}
func (s *Server) hotspot(ctx context.Context, _ *mcp.CallToolRequest, input HotspotInput) (*mcp.CallToolResult, domain.SecurityHotspot, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return toolError(err), domain.SecurityHotspot{}, nil
	}
	result, _, err := s.service.Hotspot(ctx, app.HotspotRequest{Path: path, Org: input.Org, Key: input.Key})
	if err != nil {
		return toolError(err), domain.SecurityHotspot{}, nil
	}
	return nil, result, nil
}
func (s *Server) profiles(ctx context.Context, _ *mcp.CallToolRequest, input ProfilesInput) (*mcp.CallToolResult, ProfileSummariesResult, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return profileSummariesToolError(err)
	}
	result, _, err := s.service.ProfileList(ctx, app.ProfileListRequest{Path: path, Org: input.Org})
	if err != nil {
		return profileSummariesToolError(err)
	}
	return nil, ProfileSummariesResult{Profiles: result}, nil
}
func (s *Server) projectProfiles(ctx context.Context, _ *mcp.CallToolRequest, input ProjectProfilesInput) (*mcp.CallToolResult, ProfileSummariesResult, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return profileSummariesToolError(err)
	}
	result, _, err := s.service.ProjectProfiles(ctx, app.ProjectProfilesRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey})
	if err != nil {
		return profileSummariesToolError(err)
	}
	return nil, ProfileSummariesResult{Profiles: result}, nil
}
func (s *Server) profileRules(ctx context.Context, _ *mcp.CallToolRequest, input ProfileRulesInput) (*mcp.CallToolResult, RuleSummariesResult, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return ruleSummariesToolError(err)
	}
	result, _, err := s.service.ProfileRules(ctx, app.ProfileRulesRequest{Path: path, Org: input.Org, ProfileKey: input.ProfileKey, NoCache: input.NoCache})
	if err != nil {
		return ruleSummariesToolError(err)
	}
	return nil, RuleSummariesResult{Rules: result}, nil
}
func (s *Server) rule(ctx context.Context, _ *mcp.CallToolRequest, input RuleInput) (*mcp.CallToolResult, domain.Rule, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return toolError(err), domain.Rule{}, nil
	}
	result, _, err := s.service.Rule(ctx, app.RuleRequest{Path: path, Org: input.Org, ProjectKey: input.ProjectKey, RuleKey: input.RuleKey})
	if err != nil {
		return toolError(err), domain.Rule{}, nil
	}
	return nil, result, nil
}
func (s *Server) ruleSearch(ctx context.Context, _ *mcp.CallToolRequest, input RuleSearchInput) (*mcp.CallToolResult, RuleSummariesResult, error) {
	path, err := s.allowedOptional(input.Path)
	if err != nil {
		return ruleSummariesToolError(err)
	}
	result, _, err := s.service.RuleSearch(ctx, app.RuleSearchRequest{Path: path, Org: input.Org, Query: input.Query, Language: input.Language})
	if err != nil {
		return ruleSummariesToolError(err)
	}
	return nil, RuleSummariesResult{Rules: result}, nil
}

// allowedOptional is allowed's counterpart for query/security/profile/rule
// tools, which don't require filesystem context the way scan/doctor/diff
// do — an agent can supply projectKey+org with no path at all.
func (s *Server) allowedOptional(input string) (string, error) {
	if input == "" {
		return "", nil
	}
	return s.allowed(input)
}
func (s *Server) allowed(input string) (string, error) {
	if input == "" || !filepath.IsAbs(input) {
		return "", errs.New(errs.Config, "MCP path must be an absolute directory", "Pass an absolute path.", nil)
	}
	resolved, err := app.CanonicalDirectory(input)
	if err != nil {
		return "", errs.Wrap(errs.Config, "invalid MCP repository path", "Pass an existing directory.", err)
	}
	return resolved, nil
}
func toolError(err error) *mcp.CallToolResult {
	payload, _ := json.Marshal(struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}{Code: errs.ExitCode(err), Message: errs.Redact(err.Error())})
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(payload)}}}
}

// The helpers below pair toolError with a non-nil empty slice for every
// required array field in a handler's output type. The go-sdk marshals and
// schema-validates the output value even when the handler reports failure
// via CallToolResult.IsError (the Go error return stays nil), so a
// zero-value struct here would serialize its slice fields as JSON null and
// fail the tool's own output schema instead of returning a clean tool error.
func diffToolError(err error) (*mcp.CallToolResult, domain.DiffResult, error) {
	return toolError(err), domain.DiffResult{Files: []domain.FileDiff{}}, nil
}
func scanToolError(err error) (*mcp.CallToolResult, domain.ScanResult, error) {
	return toolError(err), domain.ScanResult{Issues: []domain.Issue{}}, nil
}
func issuesToolError(err error) (*mcp.CallToolResult, IssuesResult, error) {
	return toolError(err), IssuesResult{Issues: []domain.QueryIssue{}}, nil
}
func securityToolError(err error) (*mcp.CallToolResult, domain.SecurityResult, error) {
	return toolError(err), domain.SecurityResult{Vulnerabilities: []domain.SecurityIssue{}, Hotspots: []domain.SecurityHotspot{}}, nil
}
func profileSummariesToolError(err error) (*mcp.CallToolResult, ProfileSummariesResult, error) {
	return toolError(err), ProfileSummariesResult{Profiles: []domain.QualityProfileSummary{}}, nil
}
func ruleSummariesToolError(err error) (*mcp.CallToolResult, RuleSummariesResult, error) {
	return toolError(err), RuleSummariesResult{Rules: []domain.RuleSummary{}}, nil
}
