package sonar

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/domain"
)

func TestParseMetadataRejectsForeignURL(t *testing.T) {
	base, _ := url.Parse("https://sonar.example.test")
	_, err := ParseMetadata([]byte("ceTaskId=task\nserverUrl=https://attacker.example.test\n"), base)
	if err == nil {
		t.Fatal("expected origin error")
	}
}

func TestIssuesRetriesAndUsesBranchQuery(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-value" {
			t.Errorf("authorization=%q", r.Header.Get("Authorization"))
		}
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Query().Get("branch") != "temporary" || r.URL.Query().Get("inNewCodePeriod") != "true" {
			t.Errorf("query=%s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"total":1,"issues":[{"rule":"go:S1","severity":"MAJOR","message":"bad","component":"project:src/main.go","line":3,"type":"BUG"}]}`))
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	issues, err := client.Issues(context.Background(), "project", domain.Ref{Type: "branch", Name: "temporary"})
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || issues[0].Path != "src/main.go" {
		t.Fatalf("issues=%#v", issues)
	}
}

func TestWaitTaskRespectsConfiguredTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"task":{"status":"PENDING"}}`))
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	_, err := client.WaitTask(context.Background(), "task-1", 20*time.Millisecond)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "timed out after 20ms") {
		t.Fatalf("err = %q, want it to mention \"timed out after 20ms\"", err.Error())
	}
}

func TestResolveProjectFindsUniqueAlias(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/components/show":
			w.WriteHeader(http.StatusNotFound)
		case "/api/components/search":
			_, _ = w.Write([]byte(`{"components":[{"key":"com.example.demo:demo-project","name":"demo-project"}]}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	key, err := client.ResolveProject(context.Background(), "demo-project")
	if err != nil || key != "com.example.demo:demo-project" {
		t.Fatalf("key=%q err=%v", key, err)
	}
}

func TestResolveProjectRejectsAmbiguousAlias(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/components/show" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"components":[{"key":"a:demo-project","name":"demo-project"},{"key":"b:demo-project","name":"demo-project"}]}`))
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	_, err := client.ResolveProject(context.Background(), "demo-project")
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("error=%v", err)
	}
}

func TestCheckNamesMissingProject(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/components/show" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"components":[]}`))
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	_, err := client.Check(context.Background(), "unknown-project", domain.Ref{Type: "branch"})
	if err == nil || !strings.Contains(err.Error(), "Sonar project unknown-project was not found") {
		t.Fatalf("error=%v", err)
	}
}

func TestCheckDoesNotRequireTargetPresent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/components/show":
			_, _ = w.Write([]byte(`{"component":{"key":"project","name":"Project"}}`))
		case "/api/project_branches/list":
			_, _ = w.Write([]byte(`{"branches":[{"name":"main"}]}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	key, err := client.Check(context.Background(), "project", domain.Ref{Type: "branch", Name: "develop"})
	if err != nil || key != "project" {
		t.Fatalf("key=%q err=%v", key, err)
	}
}

func TestCheckPullRequestCapability(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/components/show":
			_, _ = w.Write([]byte(`{"component":{"key":"project","name":"Project"}}`))
		case "/api/project_pull_requests/list":
			_, _ = w.Write([]byte(`{"pullRequests":[]}`))
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	key, err := client.Check(context.Background(), "project", domain.Ref{Type: "pull_request", Key: "42"})
	if err != nil || key != "project" {
		t.Fatalf("key=%q err=%v", key, err)
	}
}

func TestIssuesUsesPullRequestQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("pullRequest") != "42" || r.URL.Query().Has("branch") {
			t.Fatalf("query=%s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"total":0,"issues":[]}`))
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	client := New(config.Config{HostURL: base, Token: "token-value", Provider: domain.ProviderServer})
	if _, err := client.Issues(context.Background(), "project", domain.Ref{Type: "pull_request", Key: "42"}); err != nil {
		t.Fatal(err)
	}
}
