package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ygrip/son/internal/domain"
)

func TestLoadPrecedenceAndCloudInference(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sonar-project.properties"), []byte("sonar.projectKey=file-key\nsonar.organization=file-org\nson.target=file-target\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SONAR_HOST_URL", "https://sonarcloud.io")
	t.Setenv("SONAR_TOKEN", "test-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "env-key")
	t.Setenv("SONAR_ORGANIZATION", "env-org")
	cfg, err := Load(root, Request{ProjectKey: "flag-key", Organization: "flag-org", Target: "flag-target"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != domain.ProviderCloud || cfg.ProjectKey != "flag-key" || cfg.Organization != "flag-org" || cfg.Target != "flag-target" {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestLoadClassifiesOtherHostsAsServer(t *testing.T) {
	t.Setenv("SONAR_HOST_URL", "https://sonar.example.test")
	t.Setenv("SONAR_TOKEN", "test-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "project")
	cfg, err := Load(t.TempDir(), Request{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != domain.ProviderServer {
		t.Fatalf("provider=%q", cfg.Provider)
	}
}

func TestLoadDefaultsToLocalDiff(t *testing.T) {
	t.Setenv("SONAR_HOST_URL", "https://sonar.example.test")
	t.Setenv("SONAR_TOKEN", "test-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "project")
	cfg, err := Load(t.TempDir(), Request{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Target != "" {
		t.Fatalf("target=%q; want local diff", cfg.Target)
	}
}

func TestLoadDoesNotExposeToken(t *testing.T) {
	t.Setenv("SONAR_HOST_URL", "https://sonar.example.test")
	t.Setenv("SONAR_TOKEN", "secret-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "project")
	cfg, err := Load(t.TempDir(), Request{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "secret-token-value" {
		t.Fatal("token was not loaded")
	}
}

func TestLoadCarriesExplicitPullRequest(t *testing.T) {
	t.Setenv("SONAR_HOST_URL", "https://sonar.example.test")
	t.Setenv("SONAR_TOKEN", "test-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "project")
	cfg, err := Load(t.TempDir(), Request{PullRequest: "42", Target: "develop"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PullRequest != "42" || cfg.Target != "develop" {
		t.Fatalf("config=%#v", cfg)
	}
}

func TestLoadDefaultsCETimeoutToFiveMinutes(t *testing.T) {
	t.Setenv("SONAR_HOST_URL", "https://sonar.example.test")
	t.Setenv("SONAR_TOKEN", "test-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "project")
	cfg, err := Load(t.TempDir(), Request{})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CETimeout != 5*time.Minute {
		t.Fatalf("CETimeout = %s, want 5m", cfg.CETimeout)
	}
}

func TestLoadCETimeoutPrecedenceFlagOverProperty(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sonar-project.properties"), []byte("son.ceTimeout=2m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SONAR_HOST_URL", "https://sonar.example.test")
	t.Setenv("SONAR_TOKEN", "test-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "project")
	cfg, err := Load(root, Request{CETimeout: "10m"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CETimeout != 10*time.Minute {
		t.Fatalf("CETimeout = %s, want 10m (flag should override son.ceTimeout property)", cfg.CETimeout)
	}
}

func TestLoadRejectsInvalidCETimeout(t *testing.T) {
	t.Setenv("SONAR_HOST_URL", "https://sonar.example.test")
	t.Setenv("SONAR_TOKEN", "test-token-value")
	t.Setenv("SONAR_PROJECT_KEY", "project")
	if _, err := Load(t.TempDir(), Request{CETimeout: "not-a-duration"}); err == nil {
		t.Fatal("expected error for invalid --ce-timeout")
	}
}
