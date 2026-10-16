package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/credentials"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/projectbind"
)

type fakeOrgSource struct {
	file orgconfig.File
	err  error
}

func (f fakeOrgSource) Snapshot() (orgconfig.File, uint64, error) { return f.file, 1, f.err }

func fileWithOrgs() orgconfig.File {
	return orgconfig.File{
		Version:    1,
		DefaultOrg: "work",
		Orgs: map[string]orgconfig.OrgEntry{
			"work":     {Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "env", Value: "APP_TEST_WORK_TOKEN"}},
			"personal": {Provider: "cloud", URL: "https://sonarcloud.io", Organization: "ygrip", Token: orgconfig.TokenEntry{Type: "env", Value: "APP_TEST_PERSONAL_TOKEN"}},
		},
	}
}

func withProjectProperties(t *testing.T, root string) {
	t.Helper()
	err := os.WriteFile(filepath.Join(root, "sonar-project.properties"), []byte("sonar.projectKey=demo\n"), 0o600)
	if err != nil {
		t.Fatalf("write sonar-project.properties: %v", err)
	}
}

func TestResolveConfigExplicitOrgWins(t *testing.T) {
	t.Setenv("APP_TEST_WORK_TOKEN", "work-token")
	t.Setenv("APP_TEST_PERSONAL_TOKEN", "personal-token")
	root := t.TempDir()
	withProjectProperties(t, root)
	if err := projectbind.Save(root, projectbind.File{Org: "work"}); err != nil {
		t.Fatalf("projectbind.Save: %v", err)
	}
	svc := Service{Source: fakeOrgSource{file: fileWithOrgs()}}

	cfg, err := svc.resolveConfig(context.Background(), root, config.Request{Org: "personal"})
	if err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if cfg.Organization != "ygrip" || cfg.Token != "personal-token" {
		t.Fatalf("cfg = %#v, want personal org resolved despite work project binding", cfg)
	}
}

func TestResolveConfigProjectBindingWinsOverDefault(t *testing.T) {
	t.Setenv("APP_TEST_WORK_TOKEN", "work-token")
	t.Setenv("APP_TEST_PERSONAL_TOKEN", "personal-token")
	root := t.TempDir()
	withProjectProperties(t, root)
	if err := projectbind.Save(root, projectbind.File{Org: "personal"}); err != nil {
		t.Fatalf("projectbind.Save: %v", err)
	}
	svc := Service{Source: fakeOrgSource{file: fileWithOrgs()}} // DefaultOrg is "work"

	cfg, err := svc.resolveConfig(context.Background(), root, config.Request{})
	if err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if cfg.Organization != "ygrip" {
		t.Fatalf("cfg.Organization = %q, want ygrip (project-bound org should win over default)", cfg.Organization)
	}
}

func TestResolveConfigDefaultOrgUsedWhenUnbound(t *testing.T) {
	t.Setenv("APP_TEST_WORK_TOKEN", "work-token")
	t.Setenv("APP_TEST_PERSONAL_TOKEN", "personal-token")
	root := t.TempDir()
	withProjectProperties(t, root)
	svc := Service{Source: fakeOrgSource{file: fileWithOrgs()}}

	cfg, err := svc.resolveConfig(context.Background(), root, config.Request{})
	if err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if cfg.HostURL == nil || cfg.HostURL.Host != "sonar.company.com" {
		t.Fatalf("cfg.HostURL = %v, want the default org's host", cfg.HostURL)
	}
}

func TestResolveConfigExplicitOrgNotFoundIsHardError(t *testing.T) {
	root := t.TempDir()
	withProjectProperties(t, root)
	svc := Service{Source: fakeOrgSource{file: fileWithOrgs()}}

	_, err := svc.resolveConfig(context.Background(), root, config.Request{Org: "ghost"})
	if errs.CodeOf(err) != errs.CodeOrgNotFound {
		t.Fatalf("CodeOf(err) = %q, want %q (no silent fallback to env vars once orgs exist)", errs.CodeOf(err), errs.CodeOrgNotFound)
	}
}

func TestResolveConfigLegacyEnvVarFallbackWhenNoOrgsConfigured(t *testing.T) {
	t.Setenv("SONAR_HOST_URL", "https://legacy.example.test")
	t.Setenv("SONAR_TOKEN", "legacy-token")
	root := t.TempDir()
	withProjectProperties(t, root)
	svc := Service{Source: fakeOrgSource{file: orgconfig.File{Version: 1, Orgs: map[string]orgconfig.OrgEntry{}}}}

	cfg, err := svc.resolveConfig(context.Background(), root, config.Request{})
	if err != nil {
		t.Fatalf("resolveConfig: %v (legacy env-var mode must keep working with zero orgs configured)", err)
	}
	if cfg.HostURL == nil || cfg.HostURL.Host != "legacy.example.test" || cfg.Token != "legacy-token" {
		t.Fatalf("cfg = %#v, want legacy env-var config", cfg)
	}
}

func TestResolveOrgSkipsProjectBindingWhenRootEmpty(t *testing.T) {
	svc := Service{Source: fakeOrgSource{file: fileWithOrgs()}}
	org, source, err := svc.resolveOrg(context.Background(), "", "")
	if err != nil {
		t.Fatalf("resolveOrg: %v", err)
	}
	if org.Name != "work" || source != "default" {
		t.Fatalf("resolveOrg = %#v, %q, want default org work", org, source)
	}
}

func TestResolveConfigTokenUnavailable(t *testing.T) {
	root := t.TempDir()
	withProjectProperties(t, root)
	file := fileWithOrgs()
	file.Orgs["work"] = orgconfig.OrgEntry{Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "keychain", Value: "son/work"}}
	svc := Service{Source: fakeOrgSource{file: file}, Credentials: credentials.NewMemStore()}

	_, err := svc.resolveConfig(context.Background(), root, config.Request{})
	if errs.CodeOf(err) != errs.CodeTokenNotAvailable {
		t.Fatalf("CodeOf(err) = %q, want %q", errs.CodeOf(err), errs.CodeTokenNotAvailable)
	}
}

func TestResolveConfigKeychainTokenAvailable(t *testing.T) {
	root := t.TempDir()
	withProjectProperties(t, root)
	file := fileWithOrgs()
	file.Orgs["work"] = orgconfig.OrgEntry{Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "keychain", Value: "son/work"}}
	store := credentials.NewMemStore()
	if err := store.Set("son", "work", "keychain-token"); err != nil {
		t.Fatalf("store.Set: %v", err)
	}
	svc := Service{Source: fakeOrgSource{file: file}, Credentials: store}

	cfg, err := svc.resolveConfig(context.Background(), root, config.Request{})
	if err != nil {
		t.Fatalf("resolveConfig: %v", err)
	}
	if cfg.Token != "keychain-token" {
		t.Fatalf("cfg.Token = %q, want keychain-token", cfg.Token)
	}
}

func TestValidateScanRequestRequiresTargetForPullRequest(t *testing.T) {
	for _, target := range []string{"", "   "} {
		err := validateScanRequest(config.Request{PullRequest: "42", Target: target})
		if err == nil || !strings.Contains(err.Error(), "--target") {
			t.Fatalf("target=%q error=%v", target, err)
		}
	}
	if err := validateScanRequest(config.Request{PullRequest: "42", Target: "develop"}); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
}
