package config

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

const defaultCETimeout = 5 * time.Minute

type Request struct {
	Provider     string
	Organization string
	ProjectKey   string
	Output       string
	Target       string
	PullRequest  string
	Mode         string
	Scanner      string
	StrictLines  bool
	NoBuild      bool
	Verbose      bool
	KeepTemp     bool
	JSON         bool
	// Org selects a named connection from the global org config.
	// Empty defers to project binding, then
	// the global default org, then (only if no org is configured at all)
	// legacy SONAR_HOST_URL/SONAR_TOKEN environment variables.
	Org string
	// CETimeout is a raw duration string from --ce-timeout/son.ceTimeout,
	// e.g. "10m". Empty resolves to defaultCETimeout.
	CETimeout string
}

type Config struct {
	HostURL      *url.URL
	Token        string
	Provider     domain.Provider
	Organization string
	ProjectKey   string
	Target       string
	PullRequest  string
	Mode         domain.Mode
	Scanner      string
	StrictLines  bool
	NoBuild      bool
	Verbose      bool
	KeepTemp     bool
	JSON         bool
	Output       string
	// CETimeout is how long WaitTask waits for the Sonar Compute Engine
	// task to finish before giving up.
	CETimeout time.Duration
}

// resolveCETimeout parses --ce-timeout/son.ceTimeout into a duration,
// defaulting to defaultCETimeout when raw is empty.
func resolveCETimeout(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultCETimeout, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, errs.New(errs.Config, "--ce-timeout must be a valid duration (e.g. 5m, 90s)", "Fix the --ce-timeout value or son.ceTimeout property.", err)
	}
	if d <= 0 {
		return 0, errs.New(errs.Config, "--ce-timeout must be a positive duration", "Fix the --ce-timeout value or son.ceTimeout property.", nil)
	}
	return d, nil
}

func Load(root string, request Request) (Config, error) {
	properties, err := readProperties(filepath.Join(root, "sonar-project.properties"))
	if err != nil {
		return Config{}, err
	}
	hostRaw := strings.TrimSpace(os.Getenv("SONAR_HOST_URL"))
	if hostRaw == "" {
		return Config{}, errs.New(errs.Config, "SONAR_HOST_URL is required", "Set SONAR_HOST_URL to your SonarQube Server or SonarQube Cloud URL.", nil)
	}
	host, err := url.Parse(hostRaw)
	if err != nil || host.Scheme == "" || host.Host == "" {
		return Config{}, errs.New(errs.Config, "SONAR_HOST_URL must be an absolute URL", "Set SONAR_HOST_URL to an https URL, for example https://sonarcloud.io.", err)
	}
	if host.User != nil {
		return Config{}, errs.New(errs.Config, "SONAR_HOST_URL must not contain userinfo", "Remove credentials from SONAR_HOST_URL and use SONAR_TOKEN.", nil)
	}
	host.Path = strings.TrimSuffix(host.Path, "/")
	token := strings.TrimSpace(os.Getenv("SONAR_TOKEN"))
	if token == "" {
		return Config{}, errs.New(errs.Config, "SONAR_TOKEN is required", "Set SONAR_TOKEN in your shell environment; do not pass it as a command flag.", nil)
	}
	providerRaw := first(request.Provider, os.Getenv("SONAR_PROVIDER"), properties["sonar.provider"], string(domain.ProviderAuto))
	provider, err := resolveProvider(providerRaw, host)
	if err != nil {
		return Config{}, err
	}
	organization := first(request.Organization, os.Getenv("SONAR_ORGANIZATION"), properties["sonar.organization"])
	if provider == domain.ProviderCloud && organization == "" {
		return Config{}, errs.New(errs.Config, "organization is required for SonarQube Cloud", "Set SONAR_ORGANIZATION or pass --organization.", nil)
	}
	projectKey := first(request.ProjectKey, os.Getenv("SONAR_PROJECT_KEY"), properties["sonar.projectKey"])
	modeRaw := first(request.Mode, properties["sonar.mode"], string(domain.ModeAuto))
	mode, err := parseMode(modeRaw)
	if err != nil {
		return Config{}, err
	}
	ceTimeout, err := resolveCETimeout(first(request.CETimeout, properties["son.ceTimeout"]))
	if err != nil {
		return Config{}, err
	}
	return Config{
		HostURL: host, Token: token, Provider: provider, Organization: organization, ProjectKey: projectKey,
		Target: first(request.Target, properties["son.target"]), PullRequest: strings.TrimSpace(request.PullRequest), Mode: mode,
		Scanner: first(request.Scanner, properties["son.scanner"]), Output: request.Output, StrictLines: request.StrictLines,
		NoBuild: request.NoBuild, Verbose: request.Verbose, KeepTemp: request.KeepTemp, JSON: request.JSON,
		CETimeout: ceTimeout,
	}, nil
}

// LoadForOrg builds a Config the same way Load does, except the connection
// fields (host, token, provider, organization) come from a resolved
// domain.OrgContext and its already-resolved secret rather than
// SONAR_HOST_URL/SONAR_TOKEN/SONAR_PROVIDER/SONAR_ORGANIZATION.
func LoadForOrg(root string, request Request, org domain.OrgContext, token string) (Config, error) {
	properties, err := readProperties(filepath.Join(root, "sonar-project.properties"))
	if err != nil {
		return Config{}, err
	}
	host, err := url.Parse(org.URL)
	if err != nil || host.Scheme == "" || host.Host == "" {
		return Config{}, errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q has an invalid URL %q", org.Name, org.URL), "Run `son org edit` to fix it.", err)
	}
	host.Path = strings.TrimSuffix(host.Path, "/")
	if token == "" {
		return Config{}, errs.NewCoded(errs.Config, errs.CodeTokenNotAvailable, fmt.Sprintf("token for organization %q is not available", org.Name), "Run `son org edit`, or make the referenced credential available.", nil)
	}
	provider := org.Provider
	if provider != domain.ProviderServer && provider != domain.ProviderCloud {
		return Config{}, errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q has an invalid provider %q", org.Name, provider), "Run `son org edit` to fix it.", nil)
	}
	organization := first(org.Organization, request.Organization, properties["sonar.organization"])
	if provider == domain.ProviderCloud && organization == "" {
		return Config{}, errs.New(errs.Config, fmt.Sprintf("organization %q (SonarQube Cloud) has no Sonar organization set", org.Name), "Run `son org edit` and set --organization.", nil)
	}
	projectKey := first(request.ProjectKey, os.Getenv("SONAR_PROJECT_KEY"), properties["sonar.projectKey"])
	modeRaw := first(request.Mode, properties["sonar.mode"], string(domain.ModeAuto))
	mode, err := parseMode(modeRaw)
	if err != nil {
		return Config{}, err
	}
	ceTimeout, err := resolveCETimeout(first(request.CETimeout, properties["son.ceTimeout"]))
	if err != nil {
		return Config{}, err
	}
	return Config{
		HostURL: host, Token: token, Provider: provider, Organization: organization, ProjectKey: projectKey,
		Target: first(request.Target, properties["son.target"]), PullRequest: strings.TrimSpace(request.PullRequest), Mode: mode,
		Scanner: first(request.Scanner, properties["son.scanner"]), Output: request.Output, StrictLines: request.StrictLines,
		NoBuild: request.NoBuild, Verbose: request.Verbose, KeepTemp: request.KeepTemp, JSON: request.JSON,
		CETimeout: ceTimeout,
	}, nil
}

// ResolveProjectKey resolves a project key for query commands (overview,
// issues, security, profile, rule), which don't otherwise load a full
// Config. Precedence matches Load: explicit > SONAR_PROJECT_KEY > root
// sonar-project.properties. root may be "" (a query command invoked with
// no filesystem context), in which case only the environment variable can
// supply a key.
func ResolveProjectKey(root, explicit string) (string, error) {
	properties, err := readProperties(filepath.Join(root, "sonar-project.properties"))
	if err != nil {
		return "", err
	}
	key := first(explicit, os.Getenv("SONAR_PROJECT_KEY"), properties["sonar.projectKey"])
	if key == "" {
		return "", errs.New(errs.Config, "project key is required", "Pass --project, set SONAR_PROJECT_KEY, or add sonar.projectKey to root sonar-project.properties.", nil)
	}
	return key, nil
}

func resolveProvider(raw string, host *url.URL) (domain.Provider, error) {
	provider := domain.Provider(strings.ToLower(strings.TrimSpace(raw)))
	switch provider {
	case domain.ProviderAuto:
		hostname := strings.ToLower(host.Hostname())
		if hostname == "sonarcloud.io" || hostname == "sonarqube.us" {
			return domain.ProviderCloud, nil
		}
		return domain.ProviderServer, nil
	case domain.ProviderServer, domain.ProviderCloud:
		return provider, nil
	default:
		return "", errs.New(errs.Config, fmt.Sprintf("invalid provider %q", raw), "Use --provider auto, server, or cloud.", nil)
	}
}

func parseMode(raw string) (domain.Mode, error) {
	mode := domain.Mode(strings.ToLower(strings.TrimSpace(raw)))
	switch mode {
	case domain.ModeAuto, domain.ModeMaven, domain.ModeGradle, domain.ModeGeneric:
		return mode, nil
	default:
		return "", errs.New(errs.Config, fmt.Sprintf("invalid mode %q", raw), "Use --mode auto, maven, gradle, or generic.", nil)
	}
}

func first(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func readProperties(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, errs.Wrap(errs.Config, "cannot read sonar-project.properties", "Fix permissions or remove the unreadable file.", err)
	}
	defer file.Close()
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			key, value, found = strings.Cut(line, ":")
		}
		if found {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, errs.Wrap(errs.Config, "cannot read sonar-project.properties", "Fix the properties file and retry.", err)
	}
	return values, nil
}
