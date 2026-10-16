package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/ygrip/son/internal/credentials"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/prompt"
)

type orgAddFlags struct {
	Type           string
	URL            string
	Organization   string
	TokenEnv       string
	TokenKeychain  string
	Token          string
	Default        bool
	NonInteractive bool
}

func orgAddFlagSet(name string, stderr io.Writer) (*flag.FlagSet, *orgAddFlags) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	var f orgAddFlags
	flags.StringVar(&f.Type, "type", "", "server or cloud")
	flags.StringVar(&f.URL, "url", "", "Sonar base URL")
	flags.StringVar(&f.Organization, "organization", "", "SonarQube Cloud organization")
	flags.StringVar(&f.TokenEnv, "token-env", "", "environment variable holding the token")
	flags.StringVar(&f.TokenKeychain, "token-keychain", "", "OS keychain reference (service/account)")
	flags.StringVar(&f.Token, "token", "", "plaintext token (discouraged)")
	flags.BoolVar(&f.Default, "default", false, "set as default organization")
	flags.BoolVar(&f.NonInteractive, "non-interactive", false, "fail instead of prompting when required values are missing")
	return flags, &f
}

// orgSetup is a safe upsert: it creates the organization if name is new, or
// updates it in place (only overwriting fields the caller actually
// supplied, via runAddOrEdit/nonInteractiveOrg's existing partial-update
// logic) if name already exists. It never fails because an organization
// already exists and never creates a duplicate — orgconfig.File.Orgs is
// keyed by name, so there is at most one entry per name by construction.
func orgSetup(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	name, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son org setup <name> [--type server|cloud] [--url <url>] [--organization <org>] [--token-env <VAR>|--token-keychain <ref>|--token <value>] [--default] [--non-interactive]")
		return 2
	}
	flags, f := orgAddFlagSet("org setup", stderr)
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son org setup <name> [--type server|cloud] [--url <url>] [--organization <org>] [--token-env <VAR>|--token-keychain <ref>|--token <value>] [--default] [--non-interactive]")
		return 2
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	var existing *domain.OrgContext
	if found, ok := file.Org(name); ok {
		existing = &found
	}
	return runAddOrEdit(ctx, name, existing, f, stdin, stdout, stderr, file)
}

func orgEdit(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	name, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son org edit <name> [--type server|cloud] [--url <url>] [--organization <org>] [--token-env <VAR>|--token-keychain <ref>|--token <value>] [--default] [--non-interactive]")
		return 2
	}
	flags, f := orgAddFlagSet("org edit", stderr)
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son org edit <name> [--type server|cloud] [--url <url>] [--organization <org>] [--token-env <VAR>|--token-keychain <ref>|--token <value>] [--default] [--non-interactive]")
		return 2
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	existing, ok := file.Org(name)
	if !ok {
		return reportErr(orgNotFound(name), stderr)
	}
	return runAddOrEdit(ctx, name, &existing, f, stdin, stdout, stderr, file)
}

func runAddOrEdit(ctx context.Context, name string, existing *domain.OrgContext, f *orgAddFlags, stdin io.Reader, stdout, stderr io.Writer, file orgconfig.File) int {
	p := promptFromStdin(stdin, stdout)
	var org domain.OrgContext
	var secret string
	var err error
	if f.NonInteractive || !p.IsInteractive() {
		org, secret, err = nonInteractiveOrg(name, existing, f)
	} else {
		org, secret, err = runOrgWizard(name, existing, p, stdout)
	}
	if err != nil {
		return reportErr(err, stderr)
	}

	fmt.Fprintln(stdout, "\nTesting connection...")
	if err := probeConnection(ctx, org, secret, stdout); err != nil {
		return reportErr(err, stderr)
	}

	setDefault := f.Default
	if p.IsInteractive() && !f.NonInteractive {
		setDefault, _ = p.Confirm(fmt.Sprintf("Set %q as default org?", name), false)
	}

	if org.Token.Type == domain.TokenKeychain {
		if err := credentialStore.Set("son", name, secret); err != nil {
			return reportErr(errs.NewCoded(errs.Config, errs.CodeTokenNotAvailable, fmt.Sprintf("store token in OS credential store: %s", err), "", err), stderr)
		}
	}

	file.Orgs[name] = orgconfig.OrgEntry{
		Provider:     string(org.Provider),
		URL:          org.URL,
		Organization: org.Organization,
		Token:        orgconfig.TokenEntry{Type: string(org.Token.Type), Value: org.Token.Value},
	}
	if setDefault {
		file.DefaultOrg = name
	}
	if err := orgconfig.Save(file); err != nil {
		return reportErr(err, stderr)
	}

	verb := "added"
	if existing != nil {
		verb = "updated"
	}
	fmt.Fprintf(stdout, "✓ Organization %q %s\n", name, verb)
	if setDefault {
		fmt.Fprintf(stdout, "✓ Default organization changed to %q\n", name)
	}
	reportSaved(stdout)
	return 0
}

func promptFromStdin(stdin io.Reader, stdout io.Writer) *prompt.Prompter {
	in, _ := stdin.(*os.File)
	out, _ := stdout.(*os.File)
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	return prompt.New(in, out)
}

// wizardPrompter is the subset of *prompt.Prompter the wizard drives.
// Extracted so tests can inject a fake without needing a real terminal
// (which IsInteractive requires) — see cmd/son/org_wizard_test.go.
type wizardPrompter interface {
	Select(label string, options []string, def int) (int, error)
	Text(label, def string, validate func(string) error) (string, error)
	Masked(label string, validate func(string) error) (string, error)
	Confirm(label string, defaultYes bool) (bool, error)
}

func runOrgWizard(name string, existing *domain.OrgContext, p wizardPrompter, stdout io.Writer) (domain.OrgContext, string, error) {
	fmt.Fprintf(stdout, "Configure organization: %s\n\n", name)

	providerOptions := []string{"SonarQube Server", "SonarQube Cloud"}
	providerDefault := 0
	if existing != nil && existing.Provider == domain.ProviderCloud {
		providerDefault = 1
	}
	choice, err := p.Select("Provider:", providerOptions, providerDefault)
	if err != nil {
		return domain.OrgContext{}, "", wrapPromptErr(err)
	}
	org := domain.OrgContext{Name: name, Provider: domain.ProviderServer}
	if choice == 1 {
		org.Provider = domain.ProviderCloud
	}

	urlDefault := ""
	if existing != nil {
		urlDefault = existing.URL
	}
	urlLabel := "Server URL:"
	rawURL, err := p.Text(urlLabel, urlDefault, validateURL)
	if err != nil {
		return domain.OrgContext{}, "", wrapPromptErr(err)
	}
	org.URL = rawURL

	if org.Provider == domain.ProviderCloud {
		orgDefault := ""
		if existing != nil {
			orgDefault = existing.Organization
		}
		organization, err := p.Text("Sonar organization:", orgDefault, requireNonEmpty)
		if err != nil {
			return domain.OrgContext{}, "", wrapPromptErr(err)
		}
		org.Organization = organization
	}

	tokenOptions := []string{"OS credential store", "Environment variable", "Plaintext"}
	tokenChoice, err := p.Select("Token source:", tokenOptions, 0)
	if err != nil {
		return domain.OrgContext{}, "", wrapPromptErr(err)
	}

	var secret string
	switch tokenChoice {
	case 0:
		secret, err = p.Masked("Token:", requireNonEmpty)
		if err != nil {
			return domain.OrgContext{}, "", wrapPromptErr(err)
		}
		org.Token = domain.TokenRef{Type: domain.TokenKeychain, Value: "son/" + name}
	case 1:
		envDefault := "SONAR_" + strings.ToUpper(name) + "_TOKEN"
		envVar, err := p.Text("Environment variable:", envDefault, requireNonEmpty)
		if err != nil {
			return domain.OrgContext{}, "", wrapPromptErr(err)
		}
		org.Token = domain.TokenRef{Type: domain.TokenEnv, Value: envVar}
		// Resolve the env var now so probeConnection below authenticates with
		// the real token instead of an empty string (the reported bug: an
		// unresolved secret silently reached the auth request as "").
		secret, err = credentials.Resolve(org.Token, credentialStore)
		if err != nil {
			return domain.OrgContext{}, "", err
		}
	case 2:
		secret, err = p.Masked("Token:", requireNonEmpty)
		if err != nil {
			return domain.OrgContext{}, "", wrapPromptErr(err)
		}
		fmt.Fprintln(stdout, "⚠ Plaintext token storage is discouraged; consider OS credential store or environment variable.")
		org.Token = domain.TokenRef{Type: domain.TokenPlain, Value: secret}
	}

	return org, secret, nil
}

func nonInteractiveOrg(name string, existing *domain.OrgContext, f *orgAddFlags) (domain.OrgContext, string, error) {
	org := domain.OrgContext{Name: name}
	if existing != nil {
		org = *existing
	}
	if f.Type != "" {
		switch f.Type {
		case "server":
			org.Provider = domain.ProviderServer
		case "cloud":
			org.Provider = domain.ProviderCloud
		default:
			return domain.OrgContext{}, "", errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("--type must be \"server\" or \"cloud\", got %q", f.Type), "", nil)
		}
	}
	if f.URL != "" {
		org.URL = f.URL
	}
	if f.Organization != "" {
		org.Organization = f.Organization
	}
	if existing == nil && org.Provider == "" {
		return domain.OrgContext{}, "", missingFlag("--type")
	}
	if existing == nil && org.URL == "" {
		return domain.OrgContext{}, "", missingFlag("--url")
	}
	if err := validateURL(org.URL); err != nil {
		return domain.OrgContext{}, "", errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, err.Error(), "", nil)
	}
	if org.Provider == domain.ProviderCloud && org.Organization == "" {
		return domain.OrgContext{}, "", missingFlag("--organization (required for cloud)")
	}

	tokenFlagsSet := 0
	var secret string
	if f.TokenEnv != "" {
		tokenFlagsSet++
		org.Token = domain.TokenRef{Type: domain.TokenEnv, Value: f.TokenEnv}
		value, err := credentials.Resolve(org.Token, credentialStore)
		if err != nil {
			return domain.OrgContext{}, "", err
		}
		secret = value
	}
	if f.TokenKeychain != "" {
		tokenFlagsSet++
		org.Token = domain.TokenRef{Type: domain.TokenKeychain, Value: f.TokenKeychain}
	}
	if f.Token != "" {
		tokenFlagsSet++
		secret = f.Token
		org.Token = domain.TokenRef{Type: domain.TokenPlain, Value: f.Token}
	}
	if tokenFlagsSet > 1 {
		return domain.OrgContext{}, "", errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, "only one of --token-env, --token-keychain, --token may be given", "", nil)
	}
	if tokenFlagsSet == 0 && existing == nil {
		return domain.OrgContext{}, "", missingFlag("--token-env, --token-keychain, or --token")
	}
	if tokenFlagsSet == 0 && existing != nil {
		org.Token = existing.Token
		value, err := credentials.Resolve(org.Token, credentialStore)
		if err != nil {
			return domain.OrgContext{}, "", err
		}
		secret = value
	}
	if org.Token.Type == domain.TokenKeychain && f.TokenKeychain != "" {
		// Non-interactive keychain reference points directly at an
		// existing OS credential store entry; Son does not prompt for
		// (and cannot silently invent) the secret in this path.
		service, account, ok := splitKeychainRefForDisplay(f.TokenKeychain)
		if ok {
			if value, err := credentialStore.Get(service, account); err == nil {
				secret = value
			}
		}
	}
	return org, secret, nil
}

// shiftPositionalName extracts the leading "<name>" positional argument
// (e.g. `son org setup work --type server`), returning the remaining flag
// arguments. Go's flag.FlagSet stops parsing at the first non-flag token, so
// the name must be pulled out before flags.Parse ever sees the flag tokens
// that follow it.
func shiftPositionalName(args []string) (name string, rest []string, ok bool) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return "", nil, false
	}
	return args[0], args[1:], true
}

func missingFlag(flagName string) error {
	return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("%s is required with --non-interactive", flagName), "", nil)
}

func splitKeychainRefForDisplay(value string) (service, account string, ok bool) {
	idx := strings.Index(value, "/")
	if idx <= 0 || idx == len(value)-1 {
		return "", "", false
	}
	return value[:idx], value[idx+1:], true
}

func wrapPromptErr(err error) error {
	switch err {
	case prompt.ErrCancelled:
		return errs.NewCoded(errs.Config, "", "cancelled", "", err)
	case prompt.ErrNonInteractive:
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, "input is not a terminal; use --non-interactive with required flags", "", err)
	default:
		return err
	}
}

func validateURL(raw string) error {
	if raw == "" {
		return fmt.Errorf("URL is required")
	}
	parsed, err := url.Parse(raw)
	if err != nil || !parsed.IsAbs() || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("enter an absolute http(s) URL")
	}
	return nil
}

func requireNonEmpty(value string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("a value is required")
	}
	return nil
}

// probeConnection performs a lightweight, best-effort reachability and
// authentication check against org's Sonar instance. Full capability
// detection (branch/PR/hotspot/profile/rule support) lands in Phase 6; this
// intentionally only prints the reduced 2-line checklist.
func probeConnection(ctx context.Context, org domain.OrgContext, token string, stdout io.Writer) error {
	base, err := url.Parse(org.URL)
	if err != nil {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("invalid URL: %s", err), "", err)
	}
	client := &http.Client{Timeout: 10 * time.Second}

	reachReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return errs.NewCoded(errs.API, errs.CodeSonarUnreachable, err.Error(), "", err)
	}
	reachResp, err := client.Do(reachReq)
	if err != nil {
		return errs.NewCoded(errs.API, errs.CodeSonarUnreachable, fmt.Sprintf("connect to %s: %s", org.URL, err), "Check the URL and network connectivity.", err)
	}
	_ = reachResp.Body.Close()
	fmt.Fprintln(stdout, "✓ Connected")

	authURL := base.ResolveReference(&url.URL{Path: "api/authentication/validate"})
	authReq, err := http.NewRequestWithContext(ctx, http.MethodGet, authURL.String()+"?format=json", nil)
	if err != nil {
		return errs.NewCoded(errs.API, errs.CodeAuthFailed, err.Error(), "", err)
	}
	if token != "" {
		// Same Bearer-token scheme as internal/sonar/transport.Transport (used
		// by every real scan/query request), so this probe exercises the
		// exact auth mechanism a real Sonar call will use.
		authReq.Header.Set("Authorization", "Bearer "+token)
	}
	authResp, err := client.Do(authReq)
	if err != nil {
		return errs.NewCoded(errs.API, errs.CodeAuthFailed, fmt.Sprintf("authenticate: %s", err), "Check the token.", err)
	}
	defer authResp.Body.Close()
	var body struct {
		Valid bool `json:"valid"`
	}
	_ = json.NewDecoder(authResp.Body).Decode(&body)
	if authResp.StatusCode != http.StatusOK || !body.Valid {
		return errs.NewCoded(errs.API, errs.CodeAuthFailed, "authentication failed", "Check the token and try again.", nil)
	}
	fmt.Fprintln(stdout, "✓ Authentication valid")
	return nil
}
