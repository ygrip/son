package sonar

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonar/transport"
)

// This file implements the query/security/profile/rule Backend surface
// once, shared by internal/sonar/server and internal/sonar/cloud (which
// differ only in Cloud's organization query parameter — already handled
// transparently by transport.Transport).
// This is intentionally *not* a generic Sonar SDK: only the endpoints Son's
// query surface needs are implemented, mirroring api/issues/search's
// existing pagination pattern from client.go.

// refParams turns a domain.Ref into the branch/pullRequest query
// parameters most Sonar query endpoints accept. An empty Ref queries the
// project's default branch.
func refParams(ref domain.Ref) url.Values {
	values := url.Values{}
	switch ref.Type {
	case "branch":
		if ref.Name != "" {
			values.Set("branch", ref.Name)
		}
	case "pull_request":
		if ref.Key != "" {
			values.Set("pullRequest", ref.Key)
		}
	}
	return values
}

// FetchProject resolves key to a project identity, the same alias-matching
// behavior as Client.ResolveProject (exact key, else unique name/suffix
// match) but returning the richer domain.Project the query surface needs.
func FetchProject(ctx context.Context, t *transport.Transport, key string) (domain.Project, error) {
	if body, err := t.Get(ctx, "api/components/show", url.Values{"component": {key}}); err == nil {
		var response struct {
			Component struct {
				Key  string `json:"key"`
				Name string `json:"name"`
			} `json:"component"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return domain.Project{}, errs.Wrap(errs.API, "invalid project response", "Check SonarQube compatibility and retry.", err)
		}
		return domain.Project{Key: response.Component.Key, Name: response.Component.Name}, nil
	} else if !strings.Contains(err.Error(), "HTTP 404") {
		return domain.Project{}, err
	}
	body, err := t.Get(ctx, "api/components/search", url.Values{"qualifiers": {"TRK"}, "q": {key}, "ps": {"100"}})
	if err != nil {
		return domain.Project{}, err
	}
	var response struct {
		Components []struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		} `json:"components"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return domain.Project{}, errs.Wrap(errs.API, "invalid project search response", "Check SonarQube compatibility and retry.", err)
	}
	matches := make([]domain.Project, 0, len(response.Components))
	for _, component := range response.Components {
		if component.Name == key || strings.HasSuffix(component.Key, ":"+key) {
			matches = append(matches, domain.Project{Key: component.Key, Name: component.Name})
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return domain.Project{}, errs.NewCoded(errs.Config, errs.CodeProjectNotFound, "Sonar project "+key+" was not found", "Provide a registered project key with --project.", nil)
	default:
		keys := make([]string, len(matches))
		for i, m := range matches {
			keys[i] = m.Key
		}
		return domain.Project{}, errs.NewCoded(errs.Config, errs.CodeProjectNotFound, "Sonar project "+key+" is ambiguous: "+strings.Join(keys, ", "), "Provide the exact project key with --project.", nil)
	}
}

// FetchRef builds a Ref from mutually-exclusive branch/pr flags. It does
// not validate the ref exists on the server (unlike scan's Check) — a
// nonexistent branch/PR simply yields an empty query result, which the
// query commands surface as-is.
func FetchRef(branch, pr string) domain.Ref {
	switch {
	case branch != "":
		return domain.Ref{Type: "branch", Name: branch}
	case pr != "":
		return domain.Ref{Type: "pull_request", Key: pr}
	default:
		return domain.Ref{}
	}
}

// FetchOverview implements the son_overview / `son overview` query (§17).
func FetchOverview(ctx context.Context, t *transport.Transport, project string, ref domain.Ref) (domain.ProjectOverview, error) {
	measuresQuery := refParams(ref)
	measuresQuery.Set("component", project)
	measuresQuery.Set("metricKeys", "bugs,vulnerabilities,code_smells,coverage,duplicated_lines_density,new_violations,new_coverage")
	body, err := t.Get(ctx, "api/measures/component", measuresQuery)
	if err != nil {
		return domain.ProjectOverview{}, err
	}
	var measuresResponse struct {
		Component struct {
			Measures []struct {
				Metric string `json:"metric"`
				Value  string `json:"value"`
				Period *struct {
					Value string `json:"value"`
				} `json:"period"`
			} `json:"measures"`
		} `json:"component"`
	}
	if err := json.Unmarshal(body, &measuresResponse); err != nil {
		return domain.ProjectOverview{}, errs.Wrap(errs.API, "invalid measures response", "Check SonarQube compatibility and retry.", err)
	}
	metrics := map[string]float64{}
	newMetrics := map[string]float64{}
	for _, measure := range measuresResponse.Component.Measures {
		if value, err := strconv.ParseFloat(measure.Value, 64); err == nil {
			metrics[measure.Metric] = value
		}
		if measure.Period != nil {
			if value, err := strconv.ParseFloat(measure.Period.Value, 64); err == nil {
				newMetrics[measure.Metric] = value
			}
		}
	}

	gateQuery := refParams(ref)
	gateQuery.Set("projectKey", project)
	gateBody, err := t.Get(ctx, "api/qualitygates/project_status", gateQuery)
	if err != nil {
		return domain.ProjectOverview{}, err
	}
	var gateResponse struct {
		ProjectStatus struct {
			Status string `json:"status"`
		} `json:"projectStatus"`
	}
	if err := json.Unmarshal(gateBody, &gateResponse); err != nil {
		return domain.ProjectOverview{}, errs.Wrap(errs.API, "invalid quality gate response", "Check SonarQube compatibility and retry.", err)
	}

	return domain.ProjectOverview{
		SchemaVersion: 1,
		Project:       project,
		Ref:           ref,
		QualityGate:   gateResponse.ProjectStatus.Status,
		Metrics: domain.OverviewMetrics{
			Bugs:            int(metrics["bugs"]),
			Vulnerabilities: int(metrics["vulnerabilities"]),
			CodeSmells:      int(metrics["code_smells"]),
			Coverage:        metrics["coverage"],
			Duplication:     metrics["duplicated_lines_density"],
		},
		NewCode: domain.NewCodeMetrics{
			Issues:   int(newMetrics["new_violations"]),
			Coverage: newMetrics["new_coverage"],
		},
	}, nil
}

type rawIssue struct {
	Key       string `json:"key"`
	Rule      string `json:"rule"`
	Severity  string `json:"severity"`
	Type      string `json:"type"`
	Message   string `json:"message"`
	Component string `json:"component"`
	Line      *int   `json:"line"`
	Status    string `json:"status"`
}

func fetchIssuesRaw(ctx context.Context, t *transport.Transport, q IssueQuery, extra url.Values) ([]rawIssue, error) {
	issues := []rawIssue{}
	for page := 1; ; page++ {
		query := refParams(q.Ref)
		for key, values := range extra {
			query[key] = values
		}
		if q.Project != "" {
			query.Set("componentKeys", q.Project)
		}
		if q.Severity != "" {
			query.Set("severities", strings.ToUpper(q.Severity))
		}
		if q.Rule != "" {
			query.Set("rules", q.Rule)
		}
		if q.Statuses != "" {
			statuses := strings.Split(q.Statuses, ",")
			for i := range statuses {
				statuses[i] = strings.ToUpper(strings.TrimSpace(statuses[i]))
			}
			query.Set("issueStatuses", strings.Join(statuses, ","))
		}
		if len(q.Types) > 0 {
			query.Set("types", strings.Join(q.Types, ","))
		}
		if q.InNewCodePeriod {
			query.Set("inNewCodePeriod", "true")
		}
		query.Set("p", strconv.Itoa(page))
		query.Set("ps", "500")
		body, err := t.Get(ctx, "api/issues/search", query)
		if err != nil {
			return nil, err
		}
		var response struct {
			Total  int        `json:"total"`
			Issues []rawIssue `json:"issues"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errs.Wrap(errs.API, "invalid issues response", "Check SonarQube compatibility and retry.", err)
		}
		issues = append(issues, response.Issues...)
		if len(issues) >= response.Total || len(response.Issues) == 0 {
			break
		}
	}
	return issues, nil
}

// FetchIssues implements son_issues / `son issues` (§18).
func FetchIssues(ctx context.Context, t *transport.Transport, q IssueQuery) ([]domain.QueryIssue, error) {
	raw, err := fetchIssuesRaw(ctx, t, q, nil)
	if err != nil {
		return nil, err
	}
	issues := make([]domain.QueryIssue, 0, len(raw))
	for _, item := range raw {
		issues = append(issues, domain.QueryIssue{
			Key: item.Key, Rule: item.Rule, Severity: item.Severity, Type: item.Type,
			Message: item.Message, File: componentPath(q.Project, item.Component), Line: item.Line, Status: item.Status,
			NewCode: q.InNewCodePeriod,
		})
	}
	return issues, nil
}

// FetchIssue implements son_issue / `son issue <key>` (§18). project is
// optional; Sonar has no dedicated single-issue endpoint, so this scopes
// api/issues/search to one key instead.
func FetchIssue(ctx context.Context, t *transport.Transport, project, key string) (domain.QueryIssue, error) {
	query := url.Values{"issues": {key}}
	if project != "" {
		query.Set("componentKeys", project)
	}
	body, err := t.Get(ctx, "api/issues/search", query)
	if err != nil {
		return domain.QueryIssue{}, err
	}
	var response struct {
		Issues []rawIssue `json:"issues"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return domain.QueryIssue{}, errs.Wrap(errs.API, "invalid issues response", "Check SonarQube compatibility and retry.", err)
	}
	if len(response.Issues) == 0 {
		return domain.QueryIssue{}, errs.New(errs.API, "issue "+key+" was not found", "Check the issue key and --project.", nil)
	}
	item := response.Issues[0]
	return domain.QueryIssue{Key: item.Key, Rule: item.Rule, Severity: item.Severity, Type: item.Type, Message: item.Message, File: componentPath(project, item.Component), Line: item.Line, Status: item.Status}, nil
}

// FetchSecurityIssues implements the vulnerabilities half of `son security`
// (§19): the same issues search, scoped to VULNERABILITY type.
func FetchSecurityIssues(ctx context.Context, t *transport.Transport, q IssueQuery) ([]domain.SecurityIssue, error) {
	q.Types = []string{"VULNERABILITY"}
	raw, err := fetchIssuesRaw(ctx, t, q, nil)
	if err != nil {
		return nil, err
	}
	issues := make([]domain.SecurityIssue, 0, len(raw))
	for _, item := range raw {
		issues = append(issues, domain.SecurityIssue{Key: item.Key, Rule: item.Rule, Severity: item.Severity, Message: item.Message, File: componentPath(q.Project, item.Component), Line: item.Line, Status: item.Status})
	}
	return issues, nil
}

// FetchSecurityIssue implements `son security issue <key>`.
func FetchSecurityIssue(ctx context.Context, t *transport.Transport, project, key string) (domain.SecurityIssue, error) {
	issue, err := FetchIssue(ctx, t, project, key)
	if err != nil {
		return domain.SecurityIssue{}, err
	}
	return domain.SecurityIssue{Key: issue.Key, Rule: issue.Rule, Severity: issue.Severity, Message: issue.Message, File: issue.File, Line: issue.Line, Status: issue.Status}, nil
}

// FetchHotspots implements the hotspots half of `son security` (§19).
func FetchHotspots(ctx context.Context, t *transport.Transport, q IssueQuery) ([]domain.SecurityHotspot, error) {
	hotspots := []domain.SecurityHotspot{}
	for page := 1; ; page++ {
		query := refParams(q.Ref)
		if q.Project != "" {
			query.Set("projectKey", q.Project)
		}
		if q.InNewCodePeriod {
			query.Set("inNewCodePeriod", "true")
		}
		query.Set("p", strconv.Itoa(page))
		query.Set("ps", "500")
		body, err := t.Get(ctx, "api/hotspots/search", query)
		if err != nil {
			return nil, err
		}
		var response struct {
			Paging struct {
				Total int `json:"total"`
			} `json:"paging"`
			Hotspots []struct {
				Key                      string `json:"key"`
				RuleKey                  string `json:"ruleKey"`
				Component                string `json:"component"`
				Line                     *int   `json:"line"`
				Message                  string `json:"message"`
				Status                   string `json:"status"`
				VulnerabilityProbability string `json:"vulnerabilityProbability"`
			} `json:"hotspots"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errs.Wrap(errs.API, "invalid hotspots response", "Check SonarQube compatibility and retry.", err)
		}
		for _, item := range response.Hotspots {
			hotspots = append(hotspots, domain.SecurityHotspot{
				Key: item.Key, Rule: item.RuleKey, Message: item.Message,
				File: componentPath(q.Project, item.Component), Line: item.Line,
				Status: item.Status, VulnerabilityProbability: item.VulnerabilityProbability,
			})
		}
		if len(hotspots) >= response.Paging.Total || len(response.Hotspots) == 0 {
			break
		}
	}
	return hotspots, nil
}

// FetchHotspot implements `son hotspot <key>` via the real single-item
// api/hotspots/show endpoint.
func FetchHotspot(ctx context.Context, t *transport.Transport, key string) (domain.SecurityHotspot, error) {
	body, err := t.Get(ctx, "api/hotspots/show", url.Values{"hotspot": {key}})
	if err != nil {
		return domain.SecurityHotspot{}, err
	}
	var response struct {
		Key       string `json:"key"`
		Component struct {
			Key string `json:"key"`
		} `json:"component"`
		Project struct {
			Key string `json:"key"`
		} `json:"project"`
		Line    *int   `json:"line"`
		Message string `json:"message"`
		Status  string `json:"status"`
		Rule    struct {
			Key                      string `json:"key"`
			VulnerabilityProbability string `json:"vulnerabilityProbability"`
		} `json:"rule"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return domain.SecurityHotspot{}, errs.Wrap(errs.API, "invalid hotspot response", "Check SonarQube compatibility and retry.", err)
	}
	return domain.SecurityHotspot{
		Key: response.Key, Rule: response.Rule.Key, Message: response.Message,
		File: componentPath(response.Project.Key, response.Component.Key), Line: response.Line,
		Status: response.Status, VulnerabilityProbability: response.Rule.VulnerabilityProbability,
	}, nil
}

type rawProfile struct {
	Key             string `json:"key"`
	Name            string `json:"name"`
	Language        string `json:"language"`
	ActiveRuleCount int    `json:"activeRuleCount"`
	RulesUpdatedAt  string `json:"rulesUpdatedAt"`
}

// FetchProfiles implements `son profile list` (§20).
func FetchProfiles(ctx context.Context, t *transport.Transport) ([]domain.QualityProfileSummary, error) {
	return fetchProfiles(ctx, t, nil)
}

// FetchProjectProfiles implements `son profile project` (§20).
func FetchProjectProfiles(ctx context.Context, t *transport.Transport, project string) ([]domain.QualityProfileSummary, error) {
	return fetchProfiles(ctx, t, url.Values{"project": {project}})
}

func fetchProfiles(ctx context.Context, t *transport.Transport, extra url.Values) ([]domain.QualityProfileSummary, error) {
	query := url.Values{}
	for key, values := range extra {
		query[key] = values
	}
	body, err := t.Get(ctx, "api/qualityprofiles/search", query)
	if err != nil {
		return nil, err
	}
	var response struct {
		Profiles []rawProfile `json:"profiles"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, errs.Wrap(errs.API, "invalid quality profiles response", "Check SonarQube compatibility and retry.", err)
	}
	profiles := make([]domain.QualityProfileSummary, 0, len(response.Profiles))
	for _, profile := range response.Profiles {
		profiles = append(profiles, domain.QualityProfileSummary{Language: profile.Language, Key: profile.Key, Name: profile.Name, Rules: profile.ActiveRuleCount})
	}
	return profiles, nil
}

// FetchProfileMetadata is the cheap, single-request lookup of one profile's
// summary and rulesUpdatedAt marker — used by Phase 10's cache to check
// freshness before paying for FetchProfileRules' paginated rules/search.
func FetchProfileMetadata(ctx context.Context, t *transport.Transport, profileKey string) (domain.QualityProfileSummary, string, error) {
	body, err := t.Get(ctx, "api/qualityprofiles/search", nil)
	if err != nil {
		return domain.QualityProfileSummary{}, "", err
	}
	var response struct {
		Profiles []rawProfile `json:"profiles"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return domain.QualityProfileSummary{}, "", errs.Wrap(errs.API, "invalid quality profiles response", "Check SonarQube compatibility and retry.", err)
	}
	for _, profile := range response.Profiles {
		if profile.Key == profileKey {
			return domain.QualityProfileSummary{Language: profile.Language, Key: profile.Key, Name: profile.Name, Rules: profile.ActiveRuleCount}, profile.RulesUpdatedAt, nil
		}
	}
	return domain.QualityProfileSummary{}, "", errs.NewCoded(errs.API, errs.CodeProfileNotFound, "quality profile "+profileKey+" was not found", "Check the profile key with `son profile list`.", nil)
}

// FetchProfileRules implements son_profile_rules / the profile-rules step
// of the progressive agent retrieval flow (§21, §22). It returns the
// profile's rulesUpdatedAt as an opaque cache-freshness marker (consumed by
// Phase 10's cache).
func FetchProfileRules(ctx context.Context, t *transport.Transport, profileKey string) ([]domain.RuleSummary, string, error) {
	updateMarker := ""
	if _, marker, err := FetchProfileMetadata(ctx, t, profileKey); err == nil {
		updateMarker = marker
	}

	rules := []domain.RuleSummary{}
	for page := 1; ; page++ {
		body, err := t.Get(ctx, "api/rules/search", url.Values{"qprofile": {profileKey}, "activation": {"true"}, "p": {strconv.Itoa(page)}, "ps": {"500"}})
		if err != nil {
			return nil, "", err
		}
		var response struct {
			Total int `json:"total"`
			Rules []struct {
				Key      string `json:"key"`
				Name     string `json:"name"`
				Severity string `json:"severity"`
			} `json:"rules"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, "", errs.Wrap(errs.API, "invalid rules response", "Check SonarQube compatibility and retry.", err)
		}
		for _, rule := range response.Rules {
			rules = append(rules, domain.RuleSummary{Key: rule.Key, Name: rule.Name, Active: true, Severity: rule.Severity})
		}
		if len(rules) >= response.Total || len(response.Rules) == 0 {
			break
		}
	}
	return rules, updateMarker, nil
}

// FetchRule implements `son rule get` (§21). When project is non-empty, it
// looks up the project's active profile for the rule's language and merges
// that profile's effective severity/parameters, per §21's "effective
// project-profile configuration".
func FetchRule(ctx context.Context, t *transport.Transport, ruleKey, project string) (domain.Rule, error) {
	body, err := t.Get(ctx, "api/rules/show", url.Values{"key": {ruleKey}, "actives": {"true"}})
	if err != nil {
		return domain.Rule{}, err
	}
	var response struct {
		Rule struct {
			Key      string   `json:"key"`
			Name     string   `json:"name"`
			Lang     string   `json:"lang"`
			Severity string   `json:"severity"`
			HTMLDesc string   `json:"htmlDesc"`
			Type     string   `json:"type"`
			Tags     []string `json:"tags"`
			Params   []struct {
				Key          string `json:"key"`
				DefaultValue string `json:"defaultValue"`
			} `json:"params"`
		} `json:"rule"`
		Actives []struct {
			QProfile string `json:"qProfile"`
			Severity string `json:"severity"`
			Params   []struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			} `json:"params"`
		} `json:"actives"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return domain.Rule{}, errs.Wrap(errs.API, "invalid rule response", "Check SonarQube compatibility and retry.", err)
	}
	if response.Rule.Key == "" {
		return domain.Rule{}, errs.NewCoded(errs.API, errs.CodeRuleNotFound, "rule "+ruleKey+" was not found", "Check the rule key with `son rule search`.", nil)
	}
	parameters := map[string]string{}
	for _, param := range response.Rule.Params {
		parameters[param.Key] = param.DefaultValue
	}
	rule := domain.Rule{
		Key: response.Rule.Key, Name: response.Rule.Name, Language: response.Rule.Lang,
		Severity: response.Rule.Severity, Tags: response.Rule.Tags, Description: response.Rule.HTMLDesc,
		Parameters: parameters, Active: len(response.Actives) > 0,
	}

	if project != "" && rule.Language != "" {
		if profiles, err := FetchProjectProfiles(ctx, t, project); err == nil {
			for _, profile := range profiles {
				if profile.Language != rule.Language {
					continue
				}
				for _, active := range response.Actives {
					if active.QProfile != profile.Key {
						continue
					}
					rule.Active = true
					if active.Severity != "" {
						rule.Severity = active.Severity
					}
					for _, param := range active.Params {
						parameters[param.Key] = param.Value
					}
				}
			}
		}
	}
	return rule, nil
}

// RuleSearch implements `son rule search` (§21).
func RuleSearch(ctx context.Context, t *transport.Transport, query, language string) ([]domain.RuleSummary, error) {
	values := url.Values{"q": {query}, "ps": {"100"}}
	if language != "" {
		values.Set("languages", language)
	}
	body, err := t.Get(ctx, "api/rules/search", values)
	if err != nil {
		return nil, err
	}
	var response struct {
		Rules []struct {
			Key      string `json:"key"`
			Name     string `json:"name"`
			Severity string `json:"severity"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, errs.Wrap(errs.API, "invalid rule search response", "Check SonarQube compatibility and retry.", err)
	}
	rules := make([]domain.RuleSummary, 0, len(response.Rules))
	for _, rule := range response.Rules {
		rules = append(rules, domain.RuleSummary{Key: rule.Key, Name: rule.Name, Severity: rule.Severity})
	}
	return rules, nil
}
