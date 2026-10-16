package sonar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonar/transport"
)

// Client is Son's scan-time Sonar client (branch/PR analysis submission and
// result retrieval). It is a thin, scan-specific façade over the shared
// transport.Transport; the query/security/profile/rule surface (Phase 7+)
// goes through the internal/sonar/server and internal/sonar/cloud Backend
// adapters instead.
type Client struct {
	t *transport.Transport
}

func New(cfg config.Config) *Client {
	return &Client{t: transport.New(cfg.HostURL, cfg.Token, cfg.Provider, cfg.Organization)}
}

func (c *Client) Check(ctx context.Context, project string, ref domain.Ref) (string, error) {
	resolved, err := c.ResolveProject(ctx, project)
	if err != nil {
		return "", err
	}
	endpoint := "api/project_branches/list"
	if ref.Type == "pull_request" {
		endpoint = "api/project_pull_requests/list"
	}
	if _, err := c.t.Get(ctx, endpoint, url.Values{"project": {resolved}}); err != nil {
		return "", err
	}
	return resolved, nil
}

func (c *Client) ResolveProject(ctx context.Context, project string) (string, error) {
	if _, err := c.t.Get(ctx, "api/components/show", url.Values{"component": {project}}); err == nil {
		return project, nil
	} else if !strings.Contains(err.Error(), "HTTP 404") {
		return "", err
	}
	body, err := c.t.Get(ctx, "api/components/search", url.Values{"qualifiers": {"TRK"}, "q": {project}, "ps": {"100"}})
	if err != nil {
		return "", err
	}
	var response struct {
		Components []struct {
			Key  string `json:"key"`
			Name string `json:"name"`
		} `json:"components"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return "", errs.Wrap(errs.API, "invalid project search response", "Check SonarQube compatibility and retry.", err)
	}
	matches := make([]string, 0, len(response.Components))
	for _, component := range response.Components {
		if component.Name == project || strings.HasSuffix(component.Key, ":"+project) {
			matches = append(matches, component.Key)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return "", errs.New(errs.Config, "Sonar project "+project+" was not found", "Provide a registered project with --project or SONAR_PROJECT_KEY.", nil)
	default:
		return "", errs.New(errs.Config, "Sonar project "+project+" is ambiguous: "+strings.Join(matches, ", "), "Provide the exact project key with --project.", nil)
	}
}

type Metadata struct{ CETaskID string }

func ParseMetadata(content []byte, configured *url.URL) (Metadata, error) {
	values := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), "=")
		if found {
			values[key] = value
		}
	}
	id := values["ceTaskId"]
	if id == "" {
		return Metadata{}, errs.New(errs.API, "scanner metadata has no ceTaskId", "Ensure the scanner completed and wrote report-task.txt.", nil)
	}
	for _, key := range []string{"serverUrl", "ceTaskUrl", "dashboardUrl"} {
		if value := values[key]; value != "" {
			parsed, err := url.Parse(value)
			if err != nil || !sameOrigin(parsed, configured) {
				return Metadata{}, errs.New(errs.API, "scanner metadata URL origin differs from configured Sonar host", "Set SONAR_HOST_URL to the scanner server origin and retry.", err)
			}
		}
	}
	return Metadata{CETaskID: id}, nil
}

func (c *Client) WaitTask(ctx context.Context, taskID string, timeout time.Duration) (string, error) {
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		body, err := c.t.Get(ctx, "api/ce/task", url.Values{"id": {taskID}})
		if err != nil {
			return "", err
		}
		var response struct {
			Task struct {
				Status     string `json:"status"`
				AnalysisID string `json:"analysisId"`
			} `json:"task"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return "", errs.Wrap(errs.API, "invalid Compute Engine task response", "Check SonarQube compatibility and retry.", err)
		}
		switch response.Task.Status {
		case "SUCCESS":
			if response.Task.AnalysisID == "" {
				return "", errs.New(errs.API, "completed Compute Engine task has no analysis ID", "Retry the scan; contact Sonar administrator if it persists.", nil)
			}
			return response.Task.AnalysisID, nil
		case "FAILED", "CANCELED":
			return "", errs.New(errs.API, "Compute Engine task "+strings.ToLower(response.Task.Status), "Inspect the SonarQube task details and retry.", nil)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			return "", errs.New(errs.API, fmt.Sprintf("Compute Engine task timed out after %s", timeout), "Check SonarQube Compute Engine capacity, or raise --ce-timeout/son.ceTimeout, and retry.", nil)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func (c *Client) QualityGate(ctx context.Context, analysisID string) (domain.QualityGate, error) {
	body, err := c.t.Get(ctx, "api/qualitygates/project_status", url.Values{"analysisId": {analysisID}})
	if err != nil {
		return domain.QualityGate{}, err
	}
	var response struct {
		ProjectStatus struct {
			Status string `json:"status"`
		} `json:"projectStatus"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return domain.QualityGate{}, errs.Wrap(errs.API, "invalid quality gate response", "Check SonarQube compatibility and retry.", err)
	}
	if response.ProjectStatus.Status == "" {
		return domain.QualityGate{}, errs.New(errs.API, "quality gate response has no status", "Check SonarQube compatibility and retry.", nil)
	}
	return domain.QualityGate{Status: response.ProjectStatus.Status}, nil
}

func (c *Client) Issues(ctx context.Context, project string, ref domain.Ref) ([]domain.Issue, error) {
	issues := []domain.Issue{}
	for page := 1; ; page++ {
		query := refParams(ref)
		query.Set("componentKeys", project)
		query.Set("inNewCodePeriod", "true")
		query.Set("p", strconv.Itoa(page))
		query.Set("ps", "500")
		body, err := c.t.Get(ctx, "api/issues/search", query)
		if err != nil {
			return nil, err
		}
		var response struct {
			Total  int `json:"total"`
			Issues []struct {
				Rule      string `json:"rule"`
				Severity  string `json:"severity"`
				Message   string `json:"message"`
				Component string `json:"component"`
				Line      *int   `json:"line"`
				TextRange *struct {
					StartLine *int `json:"startLine"`
					EndLine   *int `json:"endLine"`
				} `json:"textRange"`
				Type string `json:"type"`
			} `json:"issues"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errs.Wrap(errs.API, "invalid issues response", "Check SonarQube compatibility and retry.", err)
		}
		for _, item := range response.Issues {
			if item.Rule == "" || item.Message == "" {
				return nil, errs.New(errs.API, "malformed issue response", "Check SonarQube compatibility and retry.", nil)
			}
			issue := domain.Issue{Rule: item.Rule, Severity: item.Severity, Message: item.Message, Component: item.Component, Path: componentPath(project, item.Component), Line: item.Line, Type: item.Type}
			if item.TextRange != nil {
				issue.StartLine = item.TextRange.StartLine
				issue.EndLine = item.TextRange.EndLine
			}
			issues = append(issues, issue)
		}
		if len(issues) >= response.Total || len(response.Issues) == 0 {
			break
		}
	}
	sortIssues(issues)
	return issues, nil
}

func (c *Client) DeleteBranch(ctx context.Context, project, branch string) (*domain.CleanupWarning, error) {
	response, err := c.t.PostForm(ctx, "api/project_branches/delete", url.Values{"project": {project}, "branch": {branch}})
	if err != nil {
		return &domain.CleanupWarning{Message: "temporary Sonar branch cleanup failed: " + errs.Redact(err.Error())}, nil
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode >= 200 && response.StatusCode < 300 || response.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	return &domain.CleanupWarning{Message: fmt.Sprintf("temporary Sonar branch cleanup returned HTTP %d", response.StatusCode)}, nil
}

func sameOrigin(left, right *url.URL) bool {
	return left.Scheme == right.Scheme && strings.EqualFold(left.Host, right.Host)
}
func componentPath(project, component string) string {
	return strings.TrimPrefix(strings.TrimPrefix(component, project+":"), "/")
}
func sortIssues(issues []domain.Issue) {
	for i := 1; i < len(issues); i++ {
		for j := i; j > 0 && issueLess(issues[j], issues[j-1]); j-- {
			issues[j], issues[j-1] = issues[j-1], issues[j]
		}
	}
}
func issueLess(a, b domain.Issue) bool {
	if a.Path != b.Path {
		return a.Path < b.Path
	}
	if a.Line == nil {
		return false
	}
	if b.Line == nil {
		return true
	}
	if *a.Line != *b.Line {
		return *a.Line < *b.Line
	}
	return a.Rule < b.Rule
}
