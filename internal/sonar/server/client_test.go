package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonar"
)

func newTestAdapter(t *testing.T, handler http.HandlerFunc) *Adapter {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	return New(base, "token", domain.OrgContext{Name: "work", Provider: domain.ProviderServer, URL: server.URL})
}

func TestAdapterNeverSendsOrganizationParam(t *testing.T) {
	sawOrg := false
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("organization") {
			sawOrg = true
		}
		w.Write([]byte(`{"profiles":[]}`))
	})
	if _, err := adapter.Profiles(context.Background()); err != nil {
		t.Fatalf("Profiles: %v", err)
	}
	if sawOrg {
		t.Fatalf("Server adapter request carried an organization param, want none")
	}
}

func TestAdapterIssuesPagination(t *testing.T) {
	page := 0
	var gotStatuses string
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		gotStatuses = r.URL.Query().Get("issueStatuses")
		page++
		if page == 1 {
			w.Write([]byte(`{"total":2,"issues":[{"key":"k1","rule":"go:S1","severity":"MAJOR","type":"BUG","message":"m1","component":"proj:a.go","line":1,"status":"OPEN"}]}`))
			return
		}
		w.Write([]byte(`{"total":2,"issues":[{"key":"k2","rule":"go:S2","severity":"MINOR","type":"CODE_SMELL","message":"m2","component":"proj:b.go","status":"OPEN"}]}`))
	})
	query := issueQuery("proj")
	query.Statuses = "open, confirmed"
	issues, err := adapter.Issues(context.Background(), query)
	if err != nil {
		t.Fatalf("Issues: %v", err)
	}
	if len(issues) != 2 || issues[0].Key != "k1" || issues[1].Key != "k2" {
		t.Fatalf("issues = %#v", issues)
	}
	if page != 2 {
		t.Fatalf("page = %d, want 2 (pagination should have fetched a second page)", page)
	}
	if gotStatuses != "OPEN,CONFIRMED" {
		t.Fatalf("statuses param = %q, want OPEN,CONFIRMED", gotStatuses)
	}
}

func TestAdapterIssuesInNewCodePeriodParam(t *testing.T) {
	var gotParam string
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		gotParam = r.URL.Query().Get("inNewCodePeriod")
		w.Write([]byte(`{"total":1,"issues":[{"key":"k1","rule":"go:S1","severity":"MAJOR","type":"BUG","message":"m1","component":"proj:a.go","line":1,"status":"OPEN"}]}`))
	})
	query := issueQuery("proj")
	query.InNewCodePeriod = true
	issues, err := adapter.Issues(context.Background(), query)
	if err != nil {
		t.Fatalf("Issues: %v", err)
	}
	if gotParam != "true" {
		t.Fatalf("inNewCodePeriod param = %q, want true", gotParam)
	}
	if len(issues) != 1 || !issues[0].NewCode {
		t.Fatalf("issues = %#v, want NewCode true", issues)
	}
}

func TestAdapterIssuesOmitsInNewCodePeriodParamByDefault(t *testing.T) {
	sawParam := false
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("inNewCodePeriod") {
			sawParam = true
		}
		w.Write([]byte(`{"total":0,"issues":[]}`))
	})
	if _, err := adapter.Issues(context.Background(), issueQuery("proj")); err != nil {
		t.Fatalf("Issues: %v", err)
	}
	if sawParam {
		t.Fatalf("request carried inNewCodePeriod param, want none when not requested")
	}
}

func TestAdapterHotspotsInNewCodePeriodParam(t *testing.T) {
	var gotParam string
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		gotParam = r.URL.Query().Get("inNewCodePeriod")
		w.Write([]byte(`{"paging":{"total":0},"hotspots":[]}`))
	})
	query := issueQuery("proj")
	query.InNewCodePeriod = true
	if _, err := adapter.Hotspots(context.Background(), query); err != nil {
		t.Fatalf("Hotspots: %v", err)
	}
	if gotParam != "true" {
		t.Fatalf("inNewCodePeriod param = %q, want true", gotParam)
	}
}

func TestAdapterBranchAndPRAreMutuallyExclusiveQueryParams(t *testing.T) {
	var gotBranch, gotPR string
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		gotBranch = r.URL.Query().Get("branch")
		gotPR = r.URL.Query().Get("pullRequest")
		w.Write([]byte(`{"total":0,"issues":[]}`))
	})
	q := issueQuery("proj")
	q.Ref = domain.Ref{Type: "pull_request", Key: "42"}
	if _, err := adapter.Issues(context.Background(), q); err != nil {
		t.Fatalf("Issues: %v", err)
	}
	if gotPR != "42" || gotBranch != "" {
		t.Fatalf("branch=%q pullRequest=%q, want only pullRequest set", gotBranch, gotPR)
	}
}

func TestAdapterAuthFailure(t *testing.T) {
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	_, err := adapter.Capabilities(context.Background())
	if errs.CodeOf(err) != errs.CodeAuthFailed {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeAuthFailed)
	}
}

func TestAdapterHotspotSingleGet(t *testing.T) {
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/hotspots/show" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Write([]byte(`{"key":"h1","component":{"key":"proj:a.go"},"project":{"key":"proj"},"message":"m","status":"TO_REVIEW","rule":{"key":"go:S3","vulnerabilityProbability":"HIGH"}}`))
	})
	hotspot, err := adapter.Hotspot(context.Background(), "h1")
	if err != nil {
		t.Fatalf("Hotspot: %v", err)
	}
	if hotspot.Key != "h1" || hotspot.Rule != "go:S3" || hotspot.File != "a.go" {
		t.Fatalf("hotspot = %#v", hotspot)
	}
}

func TestAdapterSecurityIssuesFiltersByVulnerabilityType(t *testing.T) {
	var gotTypes string
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		gotTypes = r.URL.Query().Get("types")
		w.Write([]byte(`{"total":0,"issues":[]}`))
	})
	if _, err := adapter.SecurityIssues(context.Background(), issueQuery("proj")); err != nil {
		t.Fatalf("SecurityIssues: %v", err)
	}
	if gotTypes != "VULNERABILITY" {
		t.Fatalf("types param = %q, want VULNERABILITY", gotTypes)
	}
}

func TestAdapterUnsupportedEndpointSurfacesHTTPStatus(t *testing.T) {
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	_, err := adapter.Hotspots(context.Background(), issueQuery("proj"))
	if err == nil {
		t.Fatalf("Hotspots succeeded against a 404, want error")
	}
}

func issueQuery(project string) sonar.IssueQuery {
	return sonar.IssueQuery{Project: project}
}

func TestAdapterProjectProfilesPassesProjectParam(t *testing.T) {
	var gotProject string
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		gotProject = r.URL.Query().Get("project")
		w.Write([]byte(`{"profiles":[{"key":"p1","name":"Sonar way","language":"go","activeRuleCount":3}]}`))
	})
	profiles, err := adapter.ProjectProfiles(context.Background(), "proj")
	if err != nil {
		t.Fatalf("ProjectProfiles: %v", err)
	}
	if gotProject != "proj" {
		t.Fatalf("project param = %q, want proj", gotProject)
	}
	if len(profiles) != 1 || profiles[0].Key != "p1" || profiles[0].Rules != 3 {
		t.Fatalf("profiles = %#v", profiles)
	}
}

func TestAdapterProfileRulesPaginatesAndReturnsUpdateMarker(t *testing.T) {
	page := 0
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/qualityprofiles/search":
			w.Write([]byte(`{"profiles":[{"key":"profile-1","name":"Sonar way","language":"go","activeRuleCount":2,"rulesUpdatedAt":"2026-01-01T00:00:00+0000"}]}`))
		case "/api/rules/search":
			page++
			if r.URL.Query().Get("qprofile") != "profile-1" || r.URL.Query().Get("activation") != "true" {
				t.Fatalf("unexpected query %s", r.URL.RawQuery)
			}
			if page == 1 {
				w.Write([]byte(`{"total":2,"rules":[{"key":"go:S1","name":"r1","severity":"MAJOR"}]}`))
				return
			}
			w.Write([]byte(`{"total":2,"rules":[{"key":"go:S2","name":"r2","severity":"MINOR"}]}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	})
	rules, marker, err := adapter.ProfileRules(context.Background(), "profile-1")
	if err != nil {
		t.Fatalf("ProfileRules: %v", err)
	}
	if len(rules) != 2 || rules[0].Key != "go:S1" || rules[1].Key != "go:S2" {
		t.Fatalf("rules = %#v", rules)
	}
	if marker != "2026-01-01T00:00:00+0000" {
		t.Fatalf("marker = %q", marker)
	}
	if page != 2 {
		t.Fatalf("page = %d, want 2 (pagination should have fetched a second page)", page)
	}
}

func TestAdapterRuleMergesActiveProfileSeverityForProject(t *testing.T) {
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/rules/show":
			if r.URL.Query().Get("key") != "go:S1" {
				t.Fatalf("key param = %q", r.URL.Query().Get("key"))
			}
			w.Write([]byte(`{"rule":{"key":"go:S1","name":"Bad rule","lang":"go","severity":"MINOR","params":[{"key":"max","defaultValue":"10"}]},"actives":[{"qProfile":"profile-1","severity":"BLOCKER","params":[{"key":"max","value":"20"}]}]}`))
		case "/api/qualityprofiles/search":
			w.Write([]byte(`{"profiles":[{"key":"profile-1","name":"Sonar way","language":"go","activeRuleCount":1}]}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	})
	rule, err := adapter.Rule(context.Background(), "go:S1", "proj")
	if err != nil {
		t.Fatalf("Rule: %v", err)
	}
	if rule.Severity != "BLOCKER" {
		t.Fatalf("Severity = %q, want BLOCKER (effective project-profile override)", rule.Severity)
	}
	if rule.Parameters["max"] != "20" {
		t.Fatalf("Parameters[max] = %q, want 20 (effective override)", rule.Parameters["max"])
	}
	if !rule.Active {
		t.Fatalf("Active = false, want true")
	}
}

func TestAdapterRuleWithoutProjectSkipsProfileMerge(t *testing.T) {
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/rules/show" {
			t.Fatalf("unexpected path %s, want no profile lookup without a project", r.URL.Path)
		}
		w.Write([]byte(`{"rule":{"key":"go:S1","name":"Bad rule","lang":"go","severity":"MINOR"},"actives":[]}`))
	})
	rule, err := adapter.Rule(context.Background(), "go:S1", "")
	if err != nil {
		t.Fatalf("Rule: %v", err)
	}
	if rule.Severity != "MINOR" || rule.Active {
		t.Fatalf("rule = %#v, want default severity and inactive", rule)
	}
}

func TestAdapterRuleNotFound(t *testing.T) {
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"rule":{},"actives":[]}`))
	})
	_, err := adapter.Rule(context.Background(), "go:ghost", "")
	if errs.CodeOf(err) != errs.CodeRuleNotFound {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeRuleNotFound)
	}
}

func TestAdapterRuleSearchPassesQueryAndLanguage(t *testing.T) {
	var gotQuery, gotLanguages string
	adapter := newTestAdapter(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		gotLanguages = r.URL.Query().Get("languages")
		w.Write([]byte(`{"rules":[{"key":"go:S1","name":"r1","severity":"MAJOR"}]}`))
	})
	rules, err := adapter.RuleSearch(context.Background(), "unused", "go")
	if err != nil {
		t.Fatalf("RuleSearch: %v", err)
	}
	if gotQuery != "unused" || gotLanguages != "go" {
		t.Fatalf("q=%q languages=%q", gotQuery, gotLanguages)
	}
	if len(rules) != 1 || rules[0].Key != "go:S1" {
		t.Fatalf("rules = %#v", rules)
	}
}
