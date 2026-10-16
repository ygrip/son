package app

import (
	"testing"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonar/cloud"
	"github.com/ygrip/son/internal/sonar/server"
)

func TestNewBackendPicksServerAdapter(t *testing.T) {
	backend, err := newBackend(domain.OrgContext{Name: "work", Provider: domain.ProviderServer, URL: "https://sonar.company.com"}, "token")
	if err != nil {
		t.Fatalf("newBackend: %v", err)
	}
	if _, ok := backend.(*server.Adapter); !ok {
		t.Fatalf("backend type = %T, want *server.Adapter", backend)
	}
}

func TestNewBackendPicksCloudAdapter(t *testing.T) {
	backend, err := newBackend(domain.OrgContext{Name: "personal", Provider: domain.ProviderCloud, URL: "https://sonarcloud.io", Organization: "ygrip"}, "token")
	if err != nil {
		t.Fatalf("newBackend: %v", err)
	}
	if _, ok := backend.(*cloud.Adapter); !ok {
		t.Fatalf("backend type = %T, want *cloud.Adapter", backend)
	}
}

func TestNewBackendRejectsInvalidProvider(t *testing.T) {
	_, err := newBackend(domain.OrgContext{Name: "broken", Provider: "enterprise", URL: "https://sonar.company.com"}, "token")
	if errs.CodeOf(err) != errs.CodeInvalidOrgConfig {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeInvalidOrgConfig)
	}
}

func TestNewBackendRejectsInvalidURL(t *testing.T) {
	_, err := newBackend(domain.OrgContext{Name: "broken", Provider: domain.ProviderServer, URL: "not-a-url"}, "token")
	if errs.CodeOf(err) != errs.CodeInvalidOrgConfig {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeInvalidOrgConfig)
	}
}
