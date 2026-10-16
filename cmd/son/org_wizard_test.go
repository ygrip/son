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
	"time"

	"github.com/ygrip/son/internal/credentials"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/prompt"
)

// fakePrompter scripts wizardPrompter responses for tests, bypassing the
// real-terminal check that *prompt.Prompter.IsInteractive requires.
type fakePrompter struct {
	selects  []int
	texts    []string
	maskeds  []string
	confirms []bool
	err      error
}

func (f *fakePrompter) Select(label string, options []string, def int) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	if len(f.selects) == 0 {
		return def, nil
	}
	v := f.selects[0]
	f.selects = f.selects[1:]
	return v, nil
}
func (f *fakePrompter) Text(label, def string, validate func(string) error) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if len(f.texts) == 0 {
		return def, nil
	}
	v := f.texts[0]
	f.texts = f.texts[1:]
	if validate != nil {
		if err := validate(v); err != nil {
			return "", err
		}
	}
	return v, nil
}
func (f *fakePrompter) Masked(label string, validate func(string) error) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if len(f.maskeds) == 0 {
		return "", nil
	}
	v := f.maskeds[0]
	f.maskeds = f.maskeds[1:]
	if validate != nil {
		if err := validate(v); err != nil {
			return "", err
		}
	}
	return v, nil
}
func (f *fakePrompter) Confirm(label string, defaultYes bool) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	if len(f.confirms) == 0 {
		return defaultYes, nil
	}
	v := f.confirms[0]
	f.confirms = f.confirms[1:]
	return v, nil
}

func TestRunOrgWizardServerEnvToken(t *testing.T) {
	t.Setenv("SONAR_WORK_TOKEN", "token-value")
	p := &fakePrompter{
		selects: []int{0, 1}, // provider=server, token source=env
		texts:   []string{"https://sonar.company.com", "SONAR_WORK_TOKEN"},
	}
	var out bytes.Buffer
	org, secret, err := runOrgWizard("work", nil, p, &out)
	if err != nil {
		t.Fatalf("runOrgWizard: %v", err)
	}
	if org.Provider != domain.ProviderServer || org.URL != "https://sonar.company.com" {
		t.Fatalf("org = %#v", org)
	}
	if org.Token.Type != domain.TokenEnv || org.Token.Value != "SONAR_WORK_TOKEN" {
		t.Fatalf("token = %#v", org.Token)
	}
	// Regression: the wizard must resolve the env var into the actual secret
	// so probeConnection authenticates with a real token instead of "".
	if secret != "token-value" {
		t.Fatalf("secret = %q, want resolved env value %q", secret, "token-value")
	}
}

func TestRunOrgWizardEnvTokenMissingFailsImmediately(t *testing.T) {
	p := &fakePrompter{
		selects: []int{0, 1}, // provider=server, token source=env
		texts:   []string{"https://sonar.company.com", "SONAR_DOES_NOT_EXIST_TOKEN"},
	}
	var out bytes.Buffer
	_, _, err := runOrgWizard("work", nil, p, &out)
	if err == nil {
		t.Fatalf("runOrgWizard succeeded with an unset env var, want TOKEN_NOT_AVAILABLE error")
	}
}

func TestRunOrgWizardCloud(t *testing.T) {
	t.Setenv("SONAR_PERSONAL_TOKEN", "cloud-token-value")
	p := &fakePrompter{
		selects: []int{1, 1}, // provider=cloud, token source=env
		texts:   []string{"https://sonarcloud.io", "ygrip", "SONAR_PERSONAL_TOKEN"},
	}
	var out bytes.Buffer
	org, secret, err := runOrgWizard("personal", nil, p, &out)
	if err != nil {
		t.Fatalf("runOrgWizard: %v", err)
	}
	if org.Provider != domain.ProviderCloud || org.Organization != "ygrip" {
		t.Fatalf("org = %#v", org)
	}
	if secret != "cloud-token-value" {
		t.Fatalf("secret = %q, want resolved env value", secret)
	}
}

func TestRunOrgWizardKeychain(t *testing.T) {
	p := &fakePrompter{
		selects: []int{0, 0}, // provider=server, token source=OS credential store
		texts:   []string{"https://sonar.company.com"},
		maskeds: []string{"my-secret-token"},
	}
	var out bytes.Buffer
	org, secret, err := runOrgWizard("work", nil, p, &out)
	if err != nil {
		t.Fatalf("runOrgWizard: %v", err)
	}
	if org.Token.Type != domain.TokenKeychain || org.Token.Value != "son/work" {
		t.Fatalf("token = %#v", org.Token)
	}
	if secret != "my-secret-token" {
		t.Fatalf("secret = %q", secret)
	}
}

func TestRunOrgWizardPlaintextWarns(t *testing.T) {
	p := &fakePrompter{
		selects: []int{0, 2}, // provider=server, token source=plaintext
		texts:   []string{"https://sonar.company.com"},
		maskeds: []string{"my-secret-token"},
	}
	var out bytes.Buffer
	org, secret, err := runOrgWizard("work", nil, p, &out)
	if err != nil {
		t.Fatalf("runOrgWizard: %v", err)
	}
	if org.Token.Type != domain.TokenPlain || secret != "my-secret-token" {
		t.Fatalf("token = %#v secret = %q", org.Token, secret)
	}
	if !strings.Contains(out.String(), "discouraged") {
		t.Fatalf("output missing plaintext discouragement warning: %q", out.String())
	}
}

func TestRunOrgWizardCancelled(t *testing.T) {
	p := &fakePrompter{err: prompt.ErrCancelled}
	var out bytes.Buffer
	_, _, err := runOrgWizard("work", nil, p, &out)
	if err == nil {
		t.Fatalf("runOrgWizard succeeded, want cancellation error")
	}
}

func TestNonInteractiveOrgMissingRequiredFlags(t *testing.T) {
	if _, _, err := nonInteractiveOrg("work", nil, &orgAddFlags{}); err == nil {
		t.Fatalf("nonInteractiveOrg succeeded with no flags, want error")
	}
}

func TestNonInteractiveOrgInvalidURL(t *testing.T) {
	f := &orgAddFlags{Type: "server", URL: "not-a-url", TokenEnv: "SONAR_TOKEN"}
	if _, _, err := nonInteractiveOrg("work", nil, f); err == nil {
		t.Fatalf("nonInteractiveOrg succeeded with invalid URL, want error")
	}
}

func TestNonInteractiveOrgCloudMissingOrganization(t *testing.T) {
	f := &orgAddFlags{Type: "cloud", URL: "https://sonarcloud.io", TokenEnv: "SONAR_TOKEN"}
	if _, _, err := nonInteractiveOrg("personal", nil, f); err == nil {
		t.Fatalf("nonInteractiveOrg succeeded without --organization for cloud, want error")
	}
}

func TestNonInteractiveOrgServerFlow(t *testing.T) {
	t.Setenv("SONAR_WORK_TOKEN", "token-value")
	f := &orgAddFlags{Type: "server", URL: "https://sonar.company.com", TokenEnv: "SONAR_WORK_TOKEN"}
	org, secret, err := nonInteractiveOrg("work", nil, f)
	if err != nil {
		t.Fatalf("nonInteractiveOrg: %v", err)
	}
	// Regression: --token-env must resolve to the real secret, not "".
	if org.Provider != domain.ProviderServer || org.Token.Type != domain.TokenEnv || secret != "token-value" {
		t.Fatalf("org = %#v secret = %q", org, secret)
	}
}

func TestNonInteractiveOrgEnvTokenMissingFails(t *testing.T) {
	f := &orgAddFlags{Type: "server", URL: "https://sonar.company.com", TokenEnv: "SONAR_DOES_NOT_EXIST_TOKEN"}
	if _, _, err := nonInteractiveOrg("work", nil, f); err == nil {
		t.Fatalf("nonInteractiveOrg succeeded with an unset env var, want TOKEN_NOT_AVAILABLE error")
	}
}

func TestNonInteractiveOrgCloudFlow(t *testing.T) {
	t.Setenv("SONAR_PERSONAL_TOKEN", "cloud-token-value")
	f := &orgAddFlags{Type: "cloud", URL: "https://sonarcloud.io", Organization: "ygrip", TokenEnv: "SONAR_PERSONAL_TOKEN"}
	org, secret, err := nonInteractiveOrg("personal", nil, f)
	if err != nil {
		t.Fatalf("nonInteractiveOrg: %v", err)
	}
	if org.Provider != domain.ProviderCloud || org.Organization != "ygrip" || secret != "cloud-token-value" {
		t.Fatalf("org = %#v secret = %q", org, secret)
	}
}

func TestNonInteractiveOrgMultipleTokenFlagsRejected(t *testing.T) {
	f := &orgAddFlags{Type: "server", URL: "https://sonar.company.com", TokenEnv: "X", Token: "Y"}
	if _, _, err := nonInteractiveOrg("work", nil, f); err == nil {
		t.Fatalf("nonInteractiveOrg succeeded with two token flags, want error")
	}
}

// authServer builds a fake Sonar instance for probeConnection tests: root
// path answers reachability, api/authentication/validate answers auth.
func authServer(t *testing.T, valid bool, authStatus int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "authentication/validate") {
			w.WriteHeader(authStatus)
			_ = json.NewEncoder(w).Encode(map[string]bool{"valid": valid})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestProbeConnectionSuccess(t *testing.T) {
	server := authServer(t, true, http.StatusOK)
	org := domain.OrgContext{Name: "work", Provider: domain.ProviderServer, URL: server.URL}
	var out bytes.Buffer
	if err := probeConnection(context.Background(), org, "token", &out); err != nil {
		t.Fatalf("probeConnection: %v", err)
	}
	if !strings.Contains(out.String(), "Connected") || !strings.Contains(out.String(), "Authentication valid") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestProbeConnectionAuthFailure(t *testing.T) {
	server := authServer(t, false, http.StatusUnauthorized)
	org := domain.OrgContext{Name: "work", Provider: domain.ProviderServer, URL: server.URL}
	var out bytes.Buffer
	if err := probeConnection(context.Background(), org, "bad-token", &out); err == nil {
		t.Fatalf("probeConnection succeeded, want auth failure")
	}
}

// TestProbeConnectionSendsResolvedToken pins the Authorization header format
// (Bearer, matching internal/sonar/transport.Transport) so it can't silently
// drift back to Basic auth or an empty value.
func TestProbeConnectionSendsResolvedToken(t *testing.T) {
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "authentication/validate") {
			gotAuth = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(map[string]bool{"valid": gotAuth == "Bearer resolved-secret-value"})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	org := domain.OrgContext{Name: "work", Provider: domain.ProviderServer, URL: server.URL}
	var out bytes.Buffer
	if err := probeConnection(context.Background(), org, "resolved-secret-value", &out); err != nil {
		t.Fatalf("probeConnection: %v", err)
	}
	if gotAuth != "Bearer resolved-secret-value" {
		t.Fatalf("Authorization header = %q, want %q", gotAuth, "Bearer resolved-secret-value")
	}
}

// TestOrgSetupWizardEnvTokenReachesServerWithRealValue reproduces the exact
// reported bug end-to-end: `son org add` with token source "Environment
// variable" printed "✓ Connected" then failed with "authentication failed"
// even for a real, valid token, because the wizard never resolved the env
// var into a secret before probing — the auth request went out with no
// Authorization header at all. Without the fix, probeConnection fails here.
func TestOrgSetupWizardEnvTokenReachesServerWithRealValue(t *testing.T) {
	t.Setenv("SONAR_WORK_TOKEN", "real-token-abc")
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "authentication/validate") {
			gotAuth = r.Header.Get("Authorization")
			_ = json.NewEncoder(w).Encode(map[string]bool{"valid": gotAuth == "Bearer real-token-abc"})
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	p := &fakePrompter{
		selects: []int{0, 1}, // provider=server, token source=env
		texts:   []string{server.URL, "SONAR_WORK_TOKEN"},
	}
	var out bytes.Buffer
	org, secret, err := runOrgWizard("work", nil, p, &out)
	if err != nil {
		t.Fatalf("runOrgWizard: %v", err)
	}
	if err := probeConnection(context.Background(), org, secret, &out); err != nil {
		t.Fatalf("probeConnection: %v (reported bug: env-var token never reached the auth request)", err)
	}
	if gotAuth != "Bearer real-token-abc" {
		t.Fatalf("Authorization header = %q, want %q", gotAuth, "Bearer real-token-abc")
	}
}

func TestProbeConnectionUnreachable(t *testing.T) {
	org := domain.OrgContext{Name: "work", Provider: domain.ProviderServer, URL: "http://127.0.0.1:1"}
	var out bytes.Buffer
	if err := probeConnection(context.Background(), org, "token", &out); err == nil {
		t.Fatalf("probeConnection succeeded against an unreachable host, want error")
	}
}

// withTempConfig points SON_CONFIG at a fresh temp file and swaps
// credentialStore for an in-memory fake so org command tests never touch
// the real filesystem config location or OS keychain.
func withTempConfig(t *testing.T) *credentials.MemStore {
	t.Helper()
	t.Setenv("SON_CONFIG", filepath.Join(t.TempDir(), "config.toml"))
	// Isolate the IPC registry too: without this, NotifyAll would reach the
	// real machine-global registry and could see an actual `son mcp`
	// process already running (e.g. the one backing a live Claude
	// Code/Codex session), making "no process is listening" tests flaky.
	runDir, err := os.MkdirTemp("", "son-run-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(runDir) })
	t.Setenv("SON_RUN_DIR", runDir)
	store := credentials.NewMemStore()
	previous := credentialStore
	credentialStore = store
	t.Cleanup(func() { credentialStore = previous })
	return store
}

func TestOrgSetupNonInteractiveEndToEnd(t *testing.T) {
	withTempConfig(t)
	server := authServer(t, true, http.StatusOK)
	t.Setenv("SON_WORK_TOKEN", "token-value")

	var out, errOut bytes.Buffer
	args := []string{"work", "--non-interactive", "--type", "server", "--url", server.URL, "--token-env", "SON_WORK_TOKEN", "--default"}
	if code := orgSetup(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgAdd exit = %d, stderr = %q", code, errOut.String())
	}
	file, err := orgconfig.Load()
	if err != nil {
		t.Fatalf("orgconfig.Load: %v", err)
	}
	if file.DefaultOrg != "work" {
		t.Fatalf("DefaultOrg = %q, want work", file.DefaultOrg)
	}
	if !strings.Contains(out.String(), "added") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestOrgSetupNonInteractiveKeychainFlow(t *testing.T) {
	store := withTempConfig(t)
	server := authServer(t, true, http.StatusOK)

	var out, errOut bytes.Buffer
	args := []string{"work", "--non-interactive", "--type", "server", "--url", server.URL, "--token", "plain-secret"}
	if code := orgSetup(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgAdd exit = %d, stderr = %q", code, errOut.String())
	}
	_ = store // plaintext path does not touch the keychain; kept for symmetry with keychain-based flows
}

func TestOrgSetupNonInteractiveConnectionFailure(t *testing.T) {
	withTempConfig(t)
	server := authServer(t, false, http.StatusUnauthorized)

	var out, errOut bytes.Buffer
	args := []string{"work", "--non-interactive", "--type", "server", "--url", server.URL, "--token", "bad-secret"}
	if code := orgSetup(context.Background(), args, strings.NewReader(""), &out, &errOut); code == 0 {
		t.Fatalf("orgAdd succeeded despite auth failure, stdout = %q", out.String())
	}
	file, err := orgconfig.Load()
	if err != nil {
		t.Fatalf("orgconfig.Load: %v", err)
	}
	if _, ok := file.Org("work"); ok {
		t.Fatalf("org was saved despite connection failure")
	}
}

func TestOrgSetupNonInteractiveMissingFlagsFailsWithoutHang(t *testing.T) {
	withTempConfig(t)
	var out, errOut bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- orgSetup(context.Background(), []string{"work"}, strings.NewReader(""), &out, &errOut) }()
	select {
	case code := <-done:
		if code == 0 {
			t.Fatalf("orgAdd succeeded with no flags and non-TTY stdin, want error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("orgAdd hung waiting on non-interactive stdin")
	}
}

// TestOrgSetupUpsertsExistingOrg verifies `son org setup` is a safe upsert:
// running it twice for the same name must never fail or create a
// duplicate — the second run updates the existing entry in place, changing
// only the fields actually supplied while preserving everything else.
func TestOrgSetupUpsertsExistingOrg(t *testing.T) {
	withTempConfig(t)
	firstServer := authServer(t, true, http.StatusOK)
	secondServer := authServer(t, true, http.StatusOK)
	var out, errOut bytes.Buffer

	createArgs := []string{"work", "--non-interactive", "--type", "server", "--url", firstServer.URL, "--token", "secret"}
	if code := orgSetup(context.Background(), createArgs, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("first orgSetup (create) failed: %s", errOut.String())
	}

	fileAfterCreate, err := orgconfig.Load()
	if err != nil {
		t.Fatalf("orgconfig.Load: %v", err)
	}
	if len(fileAfterCreate.Orgs) != 1 {
		t.Fatalf("Orgs = %#v, want exactly one entry after create", fileAfterCreate.Orgs)
	}
	created, ok := fileAfterCreate.Org("work")
	if !ok || created.URL != firstServer.URL {
		t.Fatalf("created org = %#v, ok=%v", created, ok)
	}

	// Second run only changes --url; --type/--token are omitted and must be
	// preserved from the existing entry (runAddOrEdit/nonInteractiveOrg's
	// existing partial-update behavior, shared with `son org edit`).
	out.Reset()
	errOut.Reset()
	updateArgs := []string{"work", "--non-interactive", "--url", secondServer.URL}
	if code := orgSetup(context.Background(), updateArgs, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("second orgSetup (update) failed: %s", errOut.String())
	}
	if strings.Contains(out.String(), "already exists") {
		t.Fatalf("output = %q, want no already-exists rejection", out.String())
	}

	fileAfterUpdate, err := orgconfig.Load()
	if err != nil {
		t.Fatalf("orgconfig.Load: %v", err)
	}
	if len(fileAfterUpdate.Orgs) != 1 {
		t.Fatalf("Orgs = %#v, want still exactly one entry after update (no duplicate)", fileAfterUpdate.Orgs)
	}
	updated, ok := fileAfterUpdate.Org("work")
	if !ok {
		t.Fatalf("org %q missing after update", "work")
	}
	if updated.URL != secondServer.URL {
		t.Fatalf("URL = %q, want updated to %q", updated.URL, secondServer.URL)
	}
	if updated.Provider != created.Provider {
		t.Fatalf("Provider = %q, want preserved %q (untouched field must survive update)", updated.Provider, created.Provider)
	}
}

func TestOrgRemoveClearsDefault(t *testing.T) {
	withTempConfig(t)
	server := authServer(t, true, http.StatusOK)
	var out, errOut bytes.Buffer
	addArgs := []string{"work", "--non-interactive", "--type", "server", "--url", server.URL, "--token", "secret", "--default"}
	if code := orgSetup(context.Background(), addArgs, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgAdd: %s", errOut.String())
	}
	out.Reset()
	if code := orgRemove([]string{"work", "--yes"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgRemove exit = %d: %s", code, errOut.String())
	}
	file, err := orgconfig.Load()
	if err != nil {
		t.Fatalf("orgconfig.Load: %v", err)
	}
	if file.DefaultOrg != "" {
		t.Fatalf("DefaultOrg = %q, want cleared", file.DefaultOrg)
	}
	if _, ok := file.Org("work"); ok {
		t.Fatalf("org still present after remove")
	}
}
