package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonarcache"
)

func fakeCachedQueryService(t *testing.T, backend *fakeBackend) (Service, *sonarcache.Store) {
	t.Helper()
	svc := fakeQueryService(t, backend)
	store, err := sonarcache.Open(t.TempDir())
	if err != nil {
		t.Fatalf("sonarcache.Open: %v", err)
	}
	svc.Cache = store
	return svc, store
}

func TestProfileListReturnsBackendResult(t *testing.T) {
	backend := &fakeBackend{profiles: []domain.QualityProfileSummary{{Key: "p1", Name: "Sonar way", Language: "go"}}}
	svc := fakeQueryService(t, backend)

	profiles, org, err := svc.ProfileList(context.Background(), ProfileListRequest{})
	if err != nil {
		t.Fatalf("ProfileList: %v", err)
	}
	if len(profiles) != 1 || org != "work" {
		t.Fatalf("profiles=%#v org=%q", profiles, org)
	}
}

func TestProjectProfilesResolvesProjectKey(t *testing.T) {
	backend := &fakeBackend{
		project:  domain.Project{Key: "proj"},
		profiles: []domain.QualityProfileSummary{{Key: "p1", Language: "go"}},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	profiles, org, err := svc.ProjectProfiles(context.Background(), ProjectProfilesRequest{Path: root})
	if err != nil {
		t.Fatalf("ProjectProfiles: %v", err)
	}
	if len(profiles) != 1 || org != "work" {
		t.Fatalf("profiles=%#v org=%q", profiles, org)
	}
}

func TestProjectProfilesResolvesProjectKeyViaDiscovery(t *testing.T) {
	// No --project, no SONAR_PROJECT_KEY, no sonar-project.properties: with
	// build-file/directory-name discovery, ProjectProfiles now succeeds
	// using the discovered candidate instead of failing outright.
	root := t.TempDir()
	backend := &fakeBackend{project: domain.Project{Key: filepath.Base(root)}, profiles: []domain.QualityProfileSummary{{Key: "p1"}}}
	svc := fakeQueryService(t, backend)
	profiles, _, err := svc.ProjectProfiles(context.Background(), ProjectProfilesRequest{Path: root})
	if err != nil {
		t.Fatalf("ProjectProfiles: %v", err)
	}
	if len(profiles) != 1 {
		t.Fatalf("profiles=%#v", profiles)
	}
}

func TestProjectProfilesPropagatesDiscoveredProjectResolutionError(t *testing.T) {
	// The discovered candidate (directory name) doesn't match a real Sonar
	// project: the backend rejects it, and that failure must be wrapped
	// with discovery-aware remediation, not silently swallowed.
	backend := &fakeBackend{projectErr: errs.New(errs.Config, "project not found", "", nil)}
	svc := fakeQueryService(t, backend)
	_, _, err := svc.ProjectProfiles(context.Background(), ProjectProfilesRequest{Path: t.TempDir()})
	if err == nil {
		t.Fatalf("ProjectProfiles succeeded despite backend rejecting the discovered project, want error")
	}
	if !strings.Contains(err.Error(), "could not discover Sonar project") {
		t.Fatalf("error = %v, want discovery-aware wrapping", err)
	}
}

func TestProjectProfilesPropagatesProjectKeyResolutionError(t *testing.T) {
	// Path == "" means no filesystem context at all (e.g. an MCP call with
	// no Path): discovery has nothing to read, so the original
	// "project key is required" error must still surface unchanged.
	svc := fakeQueryService(t, &fakeBackend{})
	_, _, err := svc.ProjectProfiles(context.Background(), ProjectProfilesRequest{})
	if err == nil {
		t.Fatalf("ProjectProfiles succeeded with no project key resolvable, want error")
	}
}

func TestProfileExportFiltersByLanguage(t *testing.T) {
	backend := &fakeBackend{
		project: domain.Project{Key: "proj"},
		profiles: []domain.QualityProfileSummary{
			{Key: "p1", Language: "go"},
			{Key: "p2", Language: "java"},
		},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	result, org, err := svc.ProfileExport(context.Background(), ProfileExportRequest{Path: root, Language: "go"})
	if err != nil {
		t.Fatalf("ProfileExport: %v", err)
	}
	if org != "work" || result.Org != "work" || result.Project != "proj" {
		t.Fatalf("result=%#v org=%q", result, org)
	}
	if len(result.Profiles) != 1 || result.Profiles[0].Key != "p1" {
		t.Fatalf("Profiles=%#v, want only go profile", result.Profiles)
	}
}

func TestProfileExportNoLanguageFilterReturnsAll(t *testing.T) {
	backend := &fakeBackend{
		project: domain.Project{Key: "proj"},
		profiles: []domain.QualityProfileSummary{
			{Key: "p1", Language: "go"},
			{Key: "p2", Language: "java"},
		},
	}
	svc := fakeQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	result, _, err := svc.ProfileExport(context.Background(), ProfileExportRequest{Path: root})
	if err != nil {
		t.Fatalf("ProfileExport: %v", err)
	}
	if len(result.Profiles) != 2 {
		t.Fatalf("Profiles=%#v, want both profiles", result.Profiles)
	}
}

func TestProfileRulesPassesProfileKeyToBackend(t *testing.T) {
	backend := &fakeBackend{profileRules: []domain.RuleSummary{{Key: "go:S1"}}}
	svc := fakeQueryService(t, backend)

	rules, org, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "profile-1"})
	if err != nil {
		t.Fatalf("ProfileRules: %v", err)
	}
	if len(rules) != 1 || org != "work" || backend.lastProfileKey != "profile-1" {
		t.Fatalf("rules=%#v org=%q lastProfileKey=%q", rules, org, backend.lastProfileKey)
	}
}

func TestRuleResolvesProjectWhenGiven(t *testing.T) {
	backend := &fakeBackend{
		project: domain.Project{Key: "proj"},
		rule:    domain.Rule{Key: "go:S1", Name: "Bad rule"},
	}
	svc := fakeQueryService(t, backend)

	rule, org, err := svc.Rule(context.Background(), RuleRequest{ProjectKey: "proj", RuleKey: "go:S1"})
	if err != nil {
		t.Fatalf("Rule: %v", err)
	}
	if rule.Key != "go:S1" || org != "work" || backend.lastRuleProject != "proj" {
		t.Fatalf("rule=%#v org=%q lastRuleProject=%q", rule, org, backend.lastRuleProject)
	}
}

func TestRuleWithoutProjectSkipsResolution(t *testing.T) {
	backend := &fakeBackend{rule: domain.Rule{Key: "go:S1"}}
	svc := fakeQueryService(t, backend)

	rule, org, err := svc.Rule(context.Background(), RuleRequest{RuleKey: "go:S1"})
	if err != nil {
		t.Fatalf("Rule: %v", err)
	}
	if rule.Key != "go:S1" || org != "work" || backend.lastRuleProject != "" {
		t.Fatalf("rule=%#v org=%q lastRuleProject=%q, want empty", rule, org, backend.lastRuleProject)
	}
}

func TestRuleSearchPassesQueryAndLanguage(t *testing.T) {
	backend := &fakeBackend{ruleSearch: []domain.RuleSummary{{Key: "go:S1"}, {Key: "go:S2"}}}
	svc := fakeQueryService(t, backend)

	rules, org, err := svc.RuleSearch(context.Background(), RuleSearchRequest{Query: "unused", Language: "go"})
	if err != nil {
		t.Fatalf("RuleSearch: %v", err)
	}
	if len(rules) != 2 || org != "work" {
		t.Fatalf("rules=%#v org=%q", rules, org)
	}
}

func TestProfileRulesColdCacheFetchesAndPopulates(t *testing.T) {
	backend := &fakeBackend{profileRules: []domain.RuleSummary{{Key: "go:S1"}}, profileRulesMarker: "marker-1"}
	svc, store := fakeCachedQueryService(t, backend)

	rules, org, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "p1"})
	if err != nil {
		t.Fatalf("ProfileRules: %v", err)
	}
	if len(rules) != 1 || org != "work" || backend.profileRulesCalls != 1 {
		t.Fatalf("rules=%#v org=%q backendCalls=%d", rules, org, backend.profileRulesCalls)
	}
	if backend.profileMetadataCalls != 0 {
		t.Fatalf("profileMetadataCalls=%d, want 0 (nothing cached yet, no reason to check freshness)", backend.profileMetadataCalls)
	}
	entry, ok, err := store.ProfileRules("work", "p1")
	if err != nil || !ok || entry.UpdateMarker != "marker-1" {
		t.Fatalf("cache not populated: entry=%#v ok=%v err=%v", entry, ok, err)
	}
}

func TestProfileRulesFreshCacheSkipsBackendFetch(t *testing.T) {
	backend := &fakeBackend{
		profileRules:       []domain.RuleSummary{{Key: "go:S1-stale-would-be-wrong"}},
		profileRulesMarker: "marker-1",
	}
	svc, _ := fakeCachedQueryService(t, backend)

	if _, _, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "p1"}); err != nil {
		t.Fatalf("warm-up ProfileRules: %v", err)
	}
	if backend.profileRulesCalls != 1 {
		t.Fatalf("profileRulesCalls after warm-up = %d, want 1", backend.profileRulesCalls)
	}

	backend.profileMarker = "marker-1" // live marker unchanged -> cache is fresh
	rules, org, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "p1"})
	if err != nil {
		t.Fatalf("ProfileRules: %v", err)
	}
	if org != "work" || len(rules) != 1 || rules[0].Key != "go:S1-stale-would-be-wrong" {
		t.Fatalf("rules=%#v, want the cached entry served back", rules)
	}
	if backend.profileRulesCalls != 1 {
		t.Fatalf("profileRulesCalls = %d, want still 1 (cache hit should skip the paginated fetch)", backend.profileRulesCalls)
	}
	if backend.profileMetadataCalls != 1 {
		t.Fatalf("profileMetadataCalls = %d, want 1 (freshness must be checked live, never assumed)", backend.profileMetadataCalls)
	}
}

func TestProfileRulesStaleMarkerRefetches(t *testing.T) {
	backend := &fakeBackend{
		profileRules:       []domain.RuleSummary{{Key: "go:S1"}},
		profileRulesMarker: "marker-1",
	}
	svc, _ := fakeCachedQueryService(t, backend)
	if _, _, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "p1"}); err != nil {
		t.Fatalf("warm-up ProfileRules: %v", err)
	}

	backend.profileMarker = "marker-2" // profile changed server-side
	backend.profileRules = []domain.RuleSummary{{Key: "go:S1"}, {Key: "go:S2"}}
	backend.profileRulesMarker = "marker-2"
	rules, _, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "p1"})
	if err != nil {
		t.Fatalf("ProfileRules: %v", err)
	}
	if len(rules) != 2 {
		t.Fatalf("rules=%#v, want the refetched (non-stale) rule list", rules)
	}
	if backend.profileRulesCalls != 2 {
		t.Fatalf("profileRulesCalls = %d, want 2 (a stale marker must trigger a refetch)", backend.profileRulesCalls)
	}
}

func TestProfileRulesNoCacheBypassesReadAndWrite(t *testing.T) {
	backend := &fakeBackend{profileRules: []domain.RuleSummary{{Key: "go:S1"}}, profileRulesMarker: "marker-1"}
	svc, store := fakeCachedQueryService(t, backend)

	if _, _, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "p1", NoCache: true}); err != nil {
		t.Fatalf("ProfileRules: %v", err)
	}
	if _, ok, _ := store.ProfileRules("work", "p1"); ok {
		t.Fatalf("cache was populated despite NoCache: true")
	}
	if _, _, err := svc.ProfileRules(context.Background(), ProfileRulesRequest{ProfileKey: "p1", NoCache: true}); err != nil {
		t.Fatalf("ProfileRules: %v", err)
	}
	if backend.profileRulesCalls != 2 {
		t.Fatalf("profileRulesCalls = %d, want 2 (NoCache must hit the backend every time)", backend.profileRulesCalls)
	}
}

func TestSecurityCapabilitiesCacheSkipsSecondProbe(t *testing.T) {
	backend := &fakeBackend{
		project:        domain.Project{Key: "proj"},
		capabilities:   domain.Capabilities{SecurityHotspots: true},
		securityIssues: []domain.SecurityIssue{{Key: "v1"}},
		hotspots:       []domain.SecurityHotspot{{Key: "h1"}},
	}
	svc, store := fakeCachedQueryService(t, backend)
	root := t.TempDir()
	withProjectProperties(t, root)

	if _, _, err := svc.Security(context.Background(), SecurityRequest{Path: root}); err != nil {
		t.Fatalf("Security: %v", err)
	}
	if _, ok, err := store.Capabilities("work", capabilitiesTTL); err != nil || !ok {
		t.Fatalf("capabilities cache not populated: ok=%v err=%v", ok, err)
	}

	backend.capabilities = domain.Capabilities{SecurityHotspots: false} // would now reject hotspots if re-probed
	result, _, err := svc.Security(context.Background(), SecurityRequest{Path: root, Hotspots: true})
	if err != nil {
		t.Fatalf("Security: %v, want the cached capability (hotspots supported) to still apply", err)
	}
	if len(result.Hotspots) != 1 {
		t.Fatalf("Hotspots=%#v", result.Hotspots)
	}
}
