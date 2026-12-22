package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ygrip/son/internal/domain"
)

func TestCloudRequestsCarryOrganization(t *testing.T) {
	var gotOrg string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrg = r.URL.Query().Get("organization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	tr := New(base, "token", domain.ProviderCloud, "ygrip")
	if _, err := tr.Get(context.Background(), "api/issues/search", url.Values{}); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if gotOrg != "ygrip" {
		t.Fatalf("organization param = %q, want ygrip (this is the fix for the confirmed pre-Phase-6 gap)", gotOrg)
	}
}

func TestServerRequestsNeverCarryOrganization(t *testing.T) {
	var gotOrg string
	sawParam := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrg, sawParam = r.URL.Query().Get("organization"), r.URL.Query().Has("organization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	tr := New(base, "token", domain.ProviderServer, "")
	if _, err := tr.Get(context.Background(), "api/issues/search", url.Values{}); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if sawParam {
		t.Fatalf("Server provider request carried an organization param %q, want none", gotOrg)
	}
}

func TestCloudRequestOrganizationNeverOverridesExplicitParam(t *testing.T) {
	var gotOrg string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotOrg = r.URL.Query().Get("organization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	tr := New(base, "token", domain.ProviderCloud, "ygrip")
	if _, err := tr.Get(context.Background(), "api/issues/search", url.Values{"organization": {"explicit"}}); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if gotOrg != "explicit" {
		t.Fatalf("organization param = %q, want explicit (caller-supplied value should win)", gotOrg)
	}
}

func TestGetRetriesOn5xxThenSucceeds(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	tr := New(base, "token", domain.ProviderServer, "")
	if _, err := tr.Get(context.Background(), "api/x", url.Values{}); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestGetRedactsTokenOnError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	tr := New(base, "super-secret-token", domain.ProviderServer, "")
	_, err := tr.Get(context.Background(), "api/x", url.Values{})
	if err == nil {
		t.Fatalf("Get succeeded, want error")
	}
	if strings.Contains(err.Error(), "super-secret-token") {
		t.Fatalf("token leaked in error: %q", err.Error())
	}
}

func TestCloudRequestDoesNotMutateCallerQuery(t *testing.T) {
	base, _ := url.Parse("https://sonarcloud.io")
	tr := New(base, "token", domain.ProviderCloud, "ygrip")
	query := url.Values{"component": {"demo"}}
	req, err := tr.NewRequest(context.Background(), http.MethodGet, "api/issues/search", query, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if got := req.URL.Query().Get("organization"); got != "ygrip" {
		t.Fatalf("request organization = %q, want ygrip", got)
	}
	if query.Has("organization") {
		t.Fatalf("caller query map was mutated: %v", query)
	}
}
