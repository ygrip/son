package cloud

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

func newTestAdapter(t *testing.T, organization string, handler http.HandlerFunc) *Adapter {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse: %v", err)
	}
	return New(base, "token", domain.OrgContext{Name: "personal", Provider: domain.ProviderCloud, URL: server.URL, Organization: organization})
}

func TestAdapterAlwaysSendsOrganizationParam(t *testing.T) {
	var gotOrg string
	adapter := newTestAdapter(t, "ygrip", func(w http.ResponseWriter, r *http.Request) {
		gotOrg = r.URL.Query().Get("organization")
		w.Write([]byte(`{"profiles":[]}`))
	})
	if _, err := adapter.Profiles(context.Background()); err != nil {
		t.Fatalf("Profiles: %v", err)
	}
	if gotOrg != "ygrip" {
		t.Fatalf("organization param = %q, want ygrip", gotOrg)
	}
}

func TestAdapterIssuesCarryOrganization(t *testing.T) {
	var gotOrg string
	adapter := newTestAdapter(t, "ygrip", func(w http.ResponseWriter, r *http.Request) {
		gotOrg = r.URL.Query().Get("organization")
		w.Write([]byte(`{"total":0,"issues":[]}`))
	})
	if _, err := adapter.Issues(context.Background(), sonar.IssueQuery{Project: "proj"}); err != nil {
		t.Fatalf("Issues: %v", err)
	}
	if gotOrg != "ygrip" {
		t.Fatalf("organization param = %q, want ygrip", gotOrg)
	}
}

func TestAdapterAuthFailure(t *testing.T) {
	adapter := newTestAdapter(t, "ygrip", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	})
	_, err := adapter.Capabilities(context.Background())
	if errs.CodeOf(err) != errs.CodeAuthFailed {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeAuthFailed)
	}
}

func TestAdapterHotspotUnsupported(t *testing.T) {
	adapter := newTestAdapter(t, "ygrip", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	if _, err := adapter.Hotspot(context.Background(), "h1"); err == nil {
		t.Fatalf("Hotspot succeeded against a 404, want error")
	}
}
