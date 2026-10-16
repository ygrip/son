package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// queryFakeSonar builds a fake Sonar HTTP server covering every endpoint
// the overview/issues/issue CLI commands touch, so these are true
// end-to-end integration tests through the real org config + backend
// adapter, not just the app-layer unit tests in internal/app.
func queryFakeSonar(t *testing.T, wantedStatuses ...string) *httptest.Server {
	t.Helper()
	wantStatuses := "OPEN,CONFIRMED"
	if len(wantedStatuses) > 0 {
		wantStatuses = wantedStatuses[0]
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/authentication/validate":
			json.NewEncoder(w).Encode(map[string]bool{"valid": true})
		case "/api/components/show":
			json.NewEncoder(w).Encode(map[string]any{"component": map[string]string{"key": "demo", "name": "Demo"}})
		case "/api/measures/component":
			json.NewEncoder(w).Encode(map[string]any{"component": map[string]any{"measures": []map[string]string{
				{"metric": "bugs", "value": "3"}, {"metric": "coverage", "value": "82.4"},
			}}})
		case "/api/qualitygates/project_status":
			json.NewEncoder(w).Encode(map[string]any{"projectStatus": map[string]string{"status": "ERROR"}})
		case "/api/issues/search":
			if r.URL.Query().Get("issues") != "" {
				json.NewEncoder(w).Encode(map[string]any{"issues": []map[string]any{
					{"key": "AZ1", "rule": "java:S1", "severity": "HIGH", "type": "BUG", "message": "bad", "component": "demo:Foo.java", "status": "OPEN"},
				}})
				return
			}
			if got := r.URL.Query().Get("issueStatuses"); got != wantStatuses {
				http.Error(w, "statuses="+got, http.StatusBadRequest)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"total": 1, "issues": []map[string]any{
				{"key": "AZ2", "rule": "java:S2", "severity": "MAJOR", "type": "CODE_SMELL", "message": "meh", "component": "demo:Bar.java", "status": "OPEN"},
			}})
		case "/api/hotspots/search":
			json.NewEncoder(w).Encode(map[string]any{"paging": map[string]int{"total": 1}, "hotspots": []map[string]any{
				{"key": "H1", "ruleKey": "java:S3", "component": "demo:Baz.java", "message": "risky", "status": "TO_REVIEW", "vulnerabilityProbability": "HIGH"},
			}})
		case "/api/hotspots/show":
			json.NewEncoder(w).Encode(map[string]any{"key": "H1", "component": map[string]string{"key": "demo:Baz.java"}, "project": map[string]string{"key": "demo"}, "message": "risky", "status": "TO_REVIEW", "rule": map[string]string{"key": "java:S3", "vulnerabilityProbability": "HIGH"}})
		default:
			w.WriteHeader(200)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func setupQueryOrg(t *testing.T, url string) {
	t.Helper()
	withTempConfig(t)
	var out, errOut bytes.Buffer
	args := []string{"work", "--non-interactive", "--type", "server", "--url", url, "--token", "secret", "--default"}
	if code := orgSetup(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgAdd: %s", errOut.String())
	}
}

func withRepoProperties(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sonar-project.properties"), []byte("sonar.projectKey=demo\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })
}

func TestOverviewCommandEndToEnd(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := overviewCommand(context.Background(), []string{"--json"}, &out, &errOut); code != 0 {
		t.Fatalf("overviewCommand exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"qualityGate": "ERROR"`) {
		t.Fatalf("output = %s", out.String())
	}
}

func TestIssuesCommandEndToEnd(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := issuesCommand(context.Background(), nil, &out, &errOut); code != 0 {
		t.Fatalf("issuesCommand exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "AZ2") || !strings.Contains(out.String(), "OPEN") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestIssuesCommandPassesStatusFilter(t *testing.T) {
	server := queryFakeSonar(t, "FALSE_POSITIVE,ACCEPTED")
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := issuesCommand(context.Background(), []string{"--status", "false_positive, accepted"}, &out, &errOut); code != 0 {
		t.Fatalf("issuesCommand exit=%d stderr=%s", code, errOut.String())
	}
}

func TestIssueCommandEndToEnd(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := issueCommand(context.Background(), []string{"AZ1", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("issueCommand exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "AZ1") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestOverviewCommandDirFlagTargetsOtherDirectory(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)

	repoDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(repoDir, "sonar-project.properties"), []byte("sonar.projectKey=demo\n"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	unrelatedDir := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(unrelatedDir); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	var out, errOut bytes.Buffer
	if code := overviewCommand(context.Background(), []string{"--dir", repoDir, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("overviewCommand exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"qualityGate": "ERROR"`) {
		t.Fatalf("output = %s", out.String())
	}
}

func TestOverviewCommandBranchAndPRRejected(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := overviewCommand(context.Background(), []string{"--branch", "main", "--pr", "1"}, &out, &errOut); code == 0 {
		t.Fatalf("overviewCommand succeeded with both --branch and --pr, want error")
	}
}
