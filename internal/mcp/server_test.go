package mcpserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/sonar"
)

type fakeOrgSource struct{ file orgconfig.File }

func (f fakeOrgSource) Snapshot() (orgconfig.File, uint64, error) { return f.file, 1, nil }

func fakeOrgFile() orgconfig.File {
	return orgconfig.File{
		Version:    1,
		DefaultOrg: "work",
		Orgs: map[string]orgconfig.OrgEntry{
			"work": {Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "plain", Value: "token"}},
		},
	}
}

// fakeBackend is a scriptable sonar.Backend double, mirroring
// internal/app's query test fake — this package can't import that
// unexported test type across package boundaries.
type fakeBackend struct {
	project  domain.Project
	overview domain.ProjectOverview
	issues   []domain.QueryIssue
	issue    domain.QueryIssue

	securityIssues []domain.SecurityIssue
	securityIssue  domain.SecurityIssue
	hotspots       []domain.SecurityHotspot
	hotspot        domain.SecurityHotspot

	profiles     []domain.QualityProfileSummary
	profileRules []domain.RuleSummary
	rule         domain.Rule
	ruleSearch   []domain.RuleSummary

	err error

	lastIssuesQ         sonar.IssueQuery
	lastSecurityIssuesQ sonar.IssueQuery
	lastHotspotsQ       sonar.IssueQuery
	lastProfileKey      string
	noCacheCalls        int
}

func (f *fakeBackend) Capabilities(context.Context) (domain.Capabilities, error) {
	return domain.Capabilities{SecurityHotspots: true}, nil
}
func (f *fakeBackend) ResolveProject(context.Context, string) (domain.Project, error) {
	return f.project, f.err
}
func (f *fakeBackend) ResolveRef(context.Context, string, string, string) (domain.Ref, error) {
	return domain.Ref{}, nil
}
func (f *fakeBackend) Overview(context.Context, string, domain.Ref) (domain.ProjectOverview, error) {
	return f.overview, f.err
}
func (f *fakeBackend) Issues(_ context.Context, q sonar.IssueQuery) ([]domain.QueryIssue, error) {
	f.lastIssuesQ = q
	return f.issues, f.err
}
func (f *fakeBackend) Issue(context.Context, string, string) (domain.QueryIssue, error) {
	return f.issue, f.err
}
func (f *fakeBackend) SecurityIssues(_ context.Context, q sonar.IssueQuery) ([]domain.SecurityIssue, error) {
	f.lastSecurityIssuesQ = q
	return f.securityIssues, f.err
}
func (f *fakeBackend) SecurityIssue(context.Context, string, string) (domain.SecurityIssue, error) {
	return f.securityIssue, f.err
}
func (f *fakeBackend) Hotspots(_ context.Context, q sonar.IssueQuery) ([]domain.SecurityHotspot, error) {
	f.lastHotspotsQ = q
	return f.hotspots, f.err
}
func (f *fakeBackend) Hotspot(context.Context, string) (domain.SecurityHotspot, error) {
	return f.hotspot, f.err
}
func (f *fakeBackend) Profiles(context.Context) ([]domain.QualityProfileSummary, error) {
	return f.profiles, f.err
}
func (f *fakeBackend) ProjectProfiles(context.Context, string) ([]domain.QualityProfileSummary, error) {
	return f.profiles, f.err
}
func (f *fakeBackend) ProfileMetadata(context.Context, string) (domain.QualityProfileSummary, string, error) {
	return domain.QualityProfileSummary{}, "", f.err
}
func (f *fakeBackend) ProfileRules(_ context.Context, profileKey string) ([]domain.RuleSummary, string, error) {
	f.lastProfileKey = profileKey
	return f.profileRules, "", f.err
}
func (f *fakeBackend) Rule(context.Context, string, string) (domain.Rule, error) {
	return f.rule, f.err
}
func (f *fakeBackend) RuleSearch(context.Context, string, string) ([]domain.RuleSummary, error) {
	return f.ruleSearch, f.err
}

func testServer(t *testing.T, backend *fakeBackend) *Server {
	t.Helper()
	service := app.Service{
		Source:  fakeOrgSource{file: fakeOrgFile()},
		Backend: func(domain.OrgContext, string) (sonar.Backend, error) { return backend, nil },
	}
	return &Server{service: service}
}

// TestRegisterToolsDoesNotPanic reproduces the exact class of startup crash
// a real MCP client saw as CONNECTION_CLOSED: mcp.AddTool panics at
// registration if a handler's output type doesn't infer an object-shaped
// JSON schema (a bare slice infers an array schema, which the SDK rejects).
// Every son_* tool must register cleanly.
func TestRegisterToolsDoesNotPanic(t *testing.T) {
	server := testServer(t, &fakeBackend{})
	registerTools(server)
}

func TestDiffErrorSerializesFilesAsAnEmptyArray(t *testing.T) {
	server := testServer(t, &fakeBackend{})

	result, out, err := server.diff(context.Background(), nil, DiffInput{Path: nonexistentAbsPath(t)})
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "files")
}

func TestScanErrorsSerializeIssuesAsAnEmptyArray(t *testing.T) {
	server := testServer(t, &fakeBackend{})

	for _, test := range []struct {
		name  string
		input ScanInput
	}{
		{name: "path rejected", input: ScanInput{Path: nonexistentAbsPath(t)}},
		{name: "scan fails", input: ScanInput{Path: t.TempDir()}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, out, err := server.scan(context.Background(), nil, test.input)
			if err != nil {
				t.Fatalf("scan: %v", err)
			}
			if result == nil || !result.IsError {
				t.Fatalf("result = %#v, want tool error", result)
			}
			assertNonNilArray(t, out, "issues")
		})
	}
}

func TestScanRoutesPullRequestValidation(t *testing.T) {
	server := testServer(t, &fakeBackend{})
	result, _, err := server.scan(context.Background(), nil, ScanInput{Path: t.TempDir(), PR: "42"})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result=%#v", result)
	}
	payload, err := json.Marshal(result.Content)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), "--target") {
		t.Fatalf("content=%s", payload)
	}
}

func TestIssuesErrorSerializesIssuesAsAnEmptyArray(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "boom", "", nil)}
	server := testServer(t, backend)

	result, out, err := server.issues(context.Background(), nil, IssuesInput{refInput: refInput{Org: "work", ProjectKey: "proj"}})
	if err != nil {
		t.Fatalf("issues: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "issues")
}

func TestSecurityErrorSerializesArraysAsEmpty(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "boom", "", nil)}
	server := testServer(t, backend)

	result, out, err := server.security(context.Background(), nil, SecurityInput{refInput: refInput{Org: "work", ProjectKey: "proj"}, Issues: true})
	if err != nil {
		t.Fatalf("security: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "vulnerabilities")
	assertNonNilArray(t, out, "hotspots")
}

func TestHotspotsErrorSerializesHotspotsAsAnEmptyArray(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "boom", "", nil)}
	server := testServer(t, backend)

	result, out, err := server.hotspots(context.Background(), nil, HotspotsInput{refInput: refInput{Org: "work", ProjectKey: "proj"}})
	if err != nil {
		t.Fatalf("hotspots: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "vulnerabilities")
	assertNonNilArray(t, out, "hotspots")
}

func TestProfilesErrorSerializesProfilesAsAnEmptyArray(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "boom", "", nil)}
	server := testServer(t, backend)

	result, out, err := server.profiles(context.Background(), nil, ProfilesInput{refInput: refInput{Org: "work"}})
	if err != nil {
		t.Fatalf("profiles: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "profiles")
}

func TestProjectProfilesErrorSerializesProfilesAsAnEmptyArray(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "boom", "", nil)}
	server := testServer(t, backend)

	result, out, err := server.projectProfiles(context.Background(), nil, ProjectProfilesInput{refInput: refInput{Org: "work", ProjectKey: "proj"}})
	if err != nil {
		t.Fatalf("projectProfiles: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "profiles")
}

func TestProfileRulesErrorSerializesRulesAsAnEmptyArray(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "boom", "", nil)}
	server := testServer(t, backend)

	result, out, err := server.profileRules(context.Background(), nil, ProfileRulesInput{refInput: refInput{Org: "work"}, ProfileKey: "p1"})
	if err != nil {
		t.Fatalf("profileRules: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "rules")
}

func TestRuleSearchErrorSerializesRulesAsAnEmptyArray(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "boom", "", nil)}
	server := testServer(t, backend)

	result, out, err := server.ruleSearch(context.Background(), nil, RuleSearchInput{refInput: refInput{Org: "work"}, Query: "unused"})
	if err != nil {
		t.Fatalf("ruleSearch: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want tool error", result)
	}
	assertNonNilArray(t, out, "rules")
}

// nonexistentAbsPath returns an absolute path that doesn't exist, to drive a
// handler's allowed()/allowedOptional() call into its error branch.
func nonexistentAbsPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "does-not-exist")
}

// assertNonNilArray marshals out to JSON and fails the test if the named
// top-level field is JSON null rather than an array (empty or not) — the
// exact shape the go-sdk's output schema validator rejects.
func assertNonNilArray(t *testing.T, out any, field string) {
	t.Helper()
	payload, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal result: %v", err)
	}
	raw, ok := decoded[field]
	if !ok {
		t.Fatalf("field %q missing from %s", field, payload)
	}
	if string(raw) == "null" {
		t.Fatalf("%s = null, want []", field)
	}
}

func TestOverviewRoutesOrgProjectAndRef(t *testing.T) {
	backend := &fakeBackend{project: domain.Project{Key: "proj"}, overview: domain.ProjectOverview{SchemaVersion: 1, Project: "proj", QualityGate: "OK"}}
	server := testServer(t, backend)

	result, out, err := server.overview(context.Background(), nil, OverviewInput{refInput: refInput{Org: "work", ProjectKey: "proj"}, Branch: "main"})
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if result != nil {
		t.Fatalf("result = %#v, want no tool error", result)
	}
	if out.QualityGate != "OK" {
		t.Fatalf("out = %#v", out)
	}
}

func TestIssuesRoutesSeverityAndRuleFilters(t *testing.T) {
	backend := &fakeBackend{project: domain.Project{Key: "proj"}, issues: []domain.QueryIssue{{Key: "k1"}}}
	server := testServer(t, backend)

	_, out, err := server.issues(context.Background(), nil, IssuesInput{refInput: refInput{Org: "work", ProjectKey: "proj"}, Severity: "high", Rule: "go:S1", Status: "open,confirmed", NewCode: true})
	if err != nil {
		t.Fatalf("issues: %v", err)
	}
	if len(out.Issues) != 1 {
		t.Fatalf("out = %#v", out)
	}
	if backend.lastIssuesQ.Severity != "high" || backend.lastIssuesQ.Rule != "go:S1" || backend.lastIssuesQ.Statuses != "open,confirmed" || !backend.lastIssuesQ.InNewCodePeriod {
		t.Fatalf("lastIssuesQ = %#v", backend.lastIssuesQ)
	}
}

func TestSecurityRoutesIssuesAndHotspotsFlags(t *testing.T) {
	backend := &fakeBackend{
		project:        domain.Project{Key: "proj"},
		securityIssues: []domain.SecurityIssue{{Key: "v1"}},
		hotspots:       []domain.SecurityHotspot{{Key: "h1"}},
	}
	server := testServer(t, backend)

	_, out, err := server.security(context.Background(), nil, SecurityInput{refInput: refInput{Org: "work", ProjectKey: "proj"}, Issues: true, Status: "open,confirmed", NewCode: true})
	if err != nil {
		t.Fatalf("security: %v", err)
	}
	if len(out.Vulnerabilities) != 1 || len(out.Hotspots) != 0 {
		t.Fatalf("out = %#v, want issues only", out)
	}
	if backend.lastSecurityIssuesQ.Statuses != "open,confirmed" || !backend.lastSecurityIssuesQ.InNewCodePeriod {
		t.Fatalf("lastSecurityIssuesQ = %#v", backend.lastSecurityIssuesQ)
	}
}

func TestSecurityDefaultsStatusToOpenAndConfirmed(t *testing.T) {
	backend := &fakeBackend{project: domain.Project{Key: "proj"}, securityIssues: []domain.SecurityIssue{{Key: "v1"}}}
	server := testServer(t, backend)

	if _, _, err := server.security(context.Background(), nil, SecurityInput{refInput: refInput{Org: "work", ProjectKey: "proj"}, Issues: true}); err != nil {
		t.Fatalf("security: %v", err)
	}
	if backend.lastSecurityIssuesQ.Statuses != "OPEN,CONFIRMED" {
		t.Fatalf("statuses = %q, want OPEN,CONFIRMED", backend.lastSecurityIssuesQ.Statuses)
	}
}

func TestHotspotsToolForcesHotspotsOnly(t *testing.T) {
	backend := &fakeBackend{
		project:  domain.Project{Key: "proj"},
		hotspots: []domain.SecurityHotspot{{Key: "h1"}},
	}
	server := testServer(t, backend)

	_, out, err := server.hotspots(context.Background(), nil, HotspotsInput{refInput: refInput{Org: "work", ProjectKey: "proj"}})
	if err != nil {
		t.Fatalf("hotspots: %v", err)
	}
	if len(out.Hotspots) != 1 || len(out.Vulnerabilities) != 0 {
		t.Fatalf("out = %#v, want hotspots only", out)
	}
}

func TestHotspotsToolPassesNewCodeFilter(t *testing.T) {
	backend := &fakeBackend{
		project:  domain.Project{Key: "proj"},
		hotspots: []domain.SecurityHotspot{{Key: "h1"}},
	}
	server := testServer(t, backend)

	if _, _, err := server.hotspots(context.Background(), nil, HotspotsInput{refInput: refInput{Org: "work", ProjectKey: "proj"}, NewCode: true}); err != nil {
		t.Fatalf("hotspots: %v", err)
	}
	if !backend.lastHotspotsQ.InNewCodePeriod {
		t.Fatalf("lastHotspotsQ = %#v, want InNewCodePeriod true", backend.lastHotspotsQ)
	}
}

func TestProfileRulesRoutesProfileKeyAndNoCache(t *testing.T) {
	backend := &fakeBackend{profileRules: []domain.RuleSummary{{Key: "go:S1"}}}
	server := testServer(t, backend)

	_, out, err := server.profileRules(context.Background(), nil, ProfileRulesInput{refInput: refInput{Org: "work"}, ProfileKey: "p1", NoCache: true})
	if err != nil {
		t.Fatalf("profileRules: %v", err)
	}
	if len(out.Rules) != 1 || backend.lastProfileKey != "p1" {
		t.Fatalf("out = %#v lastProfileKey = %q", out, backend.lastProfileKey)
	}
}

func TestRuleSearchRoutesQueryAndLanguage(t *testing.T) {
	backend := &fakeBackend{ruleSearch: []domain.RuleSummary{{Key: "go:S1"}, {Key: "go:S2"}}}
	server := testServer(t, backend)

	_, out, err := server.ruleSearch(context.Background(), nil, RuleSearchInput{refInput: refInput{Org: "work"}, Query: "unused", Language: "go"})
	if err != nil {
		t.Fatalf("ruleSearch: %v", err)
	}
	if len(out.Rules) != 2 {
		t.Fatalf("out = %#v", out)
	}
}

func TestPathOptionalSucceedsWithNoFilesystemContext(t *testing.T) {
	backend := &fakeBackend{profiles: []domain.QualityProfileSummary{{Key: "p1"}}}
	server := testServer(t, backend)

	result, out, err := server.profiles(context.Background(), nil, ProfilesInput{refInput: refInput{Org: "work"}})
	if err != nil {
		t.Fatalf("profiles: %v", err)
	}
	if result != nil {
		t.Fatalf("result = %#v, want no tool error with an empty path", result)
	}
	if len(out.Profiles) != 1 {
		t.Fatalf("out = %#v", out)
	}
}

func TestPathOutsideServerStartupDirectoryIsAccepted(t *testing.T) {
	backend := &fakeBackend{project: domain.Project{Key: "proj"}, overview: domain.ProjectOverview{SchemaVersion: 1, Project: "proj", QualityGate: "OK"}}
	server := testServer(t, backend)
	outside := t.TempDir()

	result, out, err := server.overview(context.Background(), nil, OverviewInput{refInput: refInput{Path: outside, Org: "work"}})
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if result != nil {
		t.Fatalf("result = %#v, want no tool error", result)
	}
	if out.QualityGate != "OK" {
		t.Fatalf("out = %#v", out)
	}
}

func TestBackendErrorRedactsSecretsInToolError(t *testing.T) {
	backend := &fakeBackend{err: errs.New(errs.API, "auth failed: token=secret-token-value", "", nil)}
	server := testServer(t, backend)

	result, _, err := server.overview(context.Background(), nil, OverviewInput{refInput: refInput{Org: "work", ProjectKey: "proj"}})
	if err != nil {
		t.Fatalf("overview: %v", err)
	}
	if result == nil || !result.IsError {
		t.Fatalf("result = %#v, want a tool error", result)
	}
	if strings.Contains(toolErrorMessage(t, result), "secret-token-value") {
		t.Fatalf("tool error leaked a secret")
	}
}

func TestToolErrorPayloadRedacted(t *testing.T) {
	err := errs.New(errs.API, "auth failed: token=secret-token-value", "", nil)
	result := toolError(err)
	if !result.IsError {
		t.Fatalf("IsError = false, want true")
	}
	if strings.Contains(toolErrorMessage(t, result), "secret-token-value") {
		t.Fatalf("tool error leaked a secret")
	}
}

// toolErrorMessage decodes the JSON payload toolError encodes into
// mcp.TextContent, without duplicating its wire shape at each call site.
func toolErrorMessage(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("Content[0] is %T, want *mcp.TextContent", result.Content[0])
	}
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(text.Text), &payload); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	return payload.Message
}
