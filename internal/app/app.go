package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/configstore"
	"github.com/ygrip/son/internal/credentials"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	gitops "github.com/ygrip/son/internal/git"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/orgresolve"
	"github.com/ygrip/son/internal/projectbind"
	"github.com/ygrip/son/internal/scanner"
	"github.com/ygrip/son/internal/sonar"
	"github.com/ygrip/son/internal/sonarcache"
)

// OrgSource supplies the current global org configuration. The default
// (fileOrgSource) re-reads config.toml on every call; Phase 4 wires in a
// configstore.Store-backed implementation that instead hands out immutable
// in-memory snapshots for long-running processes.
type OrgSource interface {
	Snapshot() (orgconfig.File, uint64, error)
}

type fileOrgSource struct{}

func (fileOrgSource) Snapshot() (orgconfig.File, uint64, error) {
	file, err := orgconfig.Load()
	return file, 0, err
}

// storeOrgSource adapts a *configstore.Store to OrgSource for long-running
// processes: Snapshot returns the store's current immutable generation
// instead of re-reading config.toml from disk on every call.
type storeOrgSource struct{ store *configstore.Store }

func (s storeOrgSource) Snapshot() (orgconfig.File, uint64, error) {
	snapshot := s.store.Current()
	return snapshot.File, snapshot.Generation, nil
}

// NewStoreSource wraps store as an OrgSource for Service.Source.
func NewStoreSource(store *configstore.Store) OrgSource {
	return storeOrgSource{store: store}
}

type Service struct {
	// Source supplies org configuration; nil uses fileOrgSource (reads
	// config.toml fresh on every call — correct for one-shot CLI
	// invocations, which must not depend on a daemon).
	Source OrgSource
	// Credentials resolves TokenRef secrets; nil uses the OS-native
	// credential store.
	Credentials credentials.Store
	// Backend builds a sonar.Backend for a resolved org+token; nil uses
	// newBackend (real Server/Cloud adapters). Tests inject a fake here
	// instead of needing a live Sonar instance.
	Backend func(domain.OrgContext, string) (sonar.Backend, error)
	// Cache is the optional on-disk profile/rule cache (Phase 10); nil
	// disables caching entirely — every query method still works, it just
	// always calls the backend directly.
	Cache *sonarcache.Store
}

func (s Service) source() OrgSource {
	if s.Source == nil {
		return fileOrgSource{}
	}
	return s.Source
}

func (s Service) credentialsStore() credentials.Store {
	if s.Credentials == nil {
		return credentials.OSStore()
	}
	return s.Credentials
}

func (s Service) backendFactory() func(domain.OrgContext, string) (sonar.Backend, error) {
	if s.Backend == nil {
		return newBackend
	}
	return s.Backend
}

// resolveOrg resolves an OrgContext for root (a repository path used only to
// look up an optional project binding — pass "" when no filesystem context
// exists, e.g. a query command invoked outside a repo) and explicitOrg
// (typically --org / MCP Org input) following the shared precedence:
// explicit > project-bound > global default (internal/orgresolve).
func (s Service) resolveOrg(_ context.Context, root, explicitOrg string) (domain.OrgContext, string, error) {
	file, _, err := s.source().Snapshot()
	if err != nil {
		return domain.OrgContext{}, "", err
	}
	boundOrg := ""
	if root != "" {
		if binding, ok, err := projectbind.Load(root); err == nil && ok {
			boundOrg = binding.Org
		}
	}
	resolution, err := orgresolve.Resolve(file, explicitOrg, boundOrg)
	if err != nil {
		return domain.OrgContext{}, "", err
	}
	return resolution.Org, resolution.Source, nil
}

// resolveConfig builds a scan/doctor Config. When no organization is
// configured at all (a fresh install, or a user who has never run `son org
// add`), it transparently falls back to the legacy
// SONAR_HOST_URL/SONAR_TOKEN environment-variable path so existing
// zero-config usage keeps working unchanged. Once any organization exists,
// a broken --org/binding/default is a hard error rather than a silent
// fallback.
func (s Service) resolveConfig(ctx context.Context, root string, request config.Request) (config.Config, error) {
	file, _, err := s.source().Snapshot()
	if err != nil {
		return config.Config{}, err
	}
	if len(file.Orgs) == 0 && request.Org == "" {
		return config.Load(root, request)
	}
	org, _, err := s.resolveOrg(ctx, root, request.Org)
	if err != nil {
		return config.Config{}, err
	}
	token, err := credentials.Resolve(org.Token, s.credentialsStore())
	if err != nil {
		return config.Config{}, err
	}
	return config.LoadForOrg(root, request, org, token)
}

type ScanRequest struct {
	Path   string
	Config config.Request
}
type DiffRequest struct {
	Path   string
	Target string
}
type DoctorRequest struct {
	Path   string
	Config config.Request
}

func (Service) Diff(ctx context.Context, request DiffRequest) (result domain.DiffResult, err error) {
	repo, err := gitops.Discover(ctx, request.Path)
	if err != nil {
		return result, err
	}
	target, _, err := targetFor(ctx, repo, request.Target)
	if err != nil {
		return result, err
	}
	snapshot, err := gitops.CreateSnapshot(ctx, repo)
	if err != nil {
		return result, err
	}
	defer func() {
		if cleanupErr := snapshot.Cleanup(); cleanupErr != nil && err == nil {
			err = cleanupErr
		}
	}()
	return gitops.Diff(ctx, repo, target, snapshot)
}

func (s Service) Scan(ctx context.Context, request ScanRequest) (result domain.ScanResult, err error) {
	if err := validateScanRequest(request.Config); err != nil {
		return result, err
	}
	repo, err := gitops.Discover(ctx, request.Path)
	if err != nil {
		return result, err
	}
	cfg, err := s.resolveConfig(ctx, repo.Root, request.Config)
	if err != nil {
		return result, err
	}
	target, _, err := targetFor(ctx, repo, cfg.Target)
	if err != nil {
		return result, err
	}
	client := sonar.New(cfg)
	analysisRef := domain.Ref{Type: "branch"}
	if cfg.PullRequest != "" {
		analysisRef = domain.Ref{Type: "pull_request", Key: cfg.PullRequest}
	}
	projectCandidate, discovered := projectCandidate(repo.Root, cfg.ProjectKey)
	resolvedProject, err := client.Check(ctx, projectCandidate, analysisRef)
	if err != nil {
		if discovered {
			return result, errs.New(errs.Config, "could not discover Sonar project from directory "+filepath.Base(repo.Root), "Pass --project, set SONAR_PROJECT_KEY, or add sonar.projectKey to root sonar-project.properties.", err)
		}
		return result, err
	}
	cfg.ProjectKey = resolvedProject
	snapshot, err := gitops.CreateSnapshot(ctx, repo)
	if err != nil {
		return result, err
	}
	keep := cfg.KeepTemp
	defer func() {
		if keep {
			if result.TemporaryPath == "" {
				result.TemporaryPath = snapshot.TempDir
			}
			return
		}
		if cleanupErr := snapshot.Cleanup(); cleanupErr != nil {
			err = cleanup(err, cleanupErr)
		}
	}()
	workspace, err := gitops.CreateWorkspace(ctx, repo, target, snapshot)
	if err != nil {
		return result, err
	}
	defer func() {
		if keep {
			result.TemporaryPath = workspace.Path
			return
		}
		if cleanupErr := workspace.Cleanup(); cleanupErr != nil {
			err = cleanup(err, cleanupErr)
		}
	}()
	diff, err := gitops.Diff(ctx, repo, target, snapshot)
	if err != nil {
		return result, err
	}
	analyzer, err := scanner.Detect(workspace.Path, cfg)
	if err != nil {
		return result, err
	}
	if err := analyzer.Prepare(ctx, workspace.Path); err != nil {
		return result, err
	}
	scan, err := analyzer.Run(ctx, scanner.Request{Config: cfg, Workspace: workspace.Path, SnapshotSHA: snapshot.SHA, SourceBranch: repo.Branch, Target: target.BranchName(), PullRequest: cfg.PullRequest, RepoRoot: repo.Root})
	if err != nil {
		return result, err
	}
	verboseLog := ""
	if cfg.Verbose {
		verboseLog = fmt.Sprintf("runner cwd: %s\nrunner command: %s\n%s", workspace.Path, scan.Command, scan.Output)
	}
	if scan.Branch != "" {
		defer func() {
			warning, cleanupErr := client.DeleteBranch(context.WithoutCancel(ctx), cfg.ProjectKey, scan.Branch)
			if cleanupErr != nil {
				warning = &domain.CleanupWarning{Message: errs.Redact(cleanupErr.Error())}
			}
			if warning != nil {
				result.CleanupWarnings = append(result.CleanupWarnings, *warning)
				if err != nil {
					err = fmt.Errorf("%w; cleanup warning: %s", err, warning.Message)
				}
			}
		}()
	}
	metadataBytes, readErr := os.ReadFile(scan.MetadataPath)
	if readErr != nil {
		return result, errs.Wrap(errs.API, "cannot read scanner report-task.txt", "Ensure scanner completed successfully and retry.", readErr)
	}
	metadata, err := sonar.ParseMetadata(metadataBytes, cfg.HostURL)
	if err != nil {
		return result, err
	}
	analysisID, err := client.WaitTask(ctx, metadata.CETaskID, cfg.CETimeout)
	if err != nil {
		return result, err
	}
	gate, err := client.QualityGate(ctx, analysisID)
	if err != nil {
		return result, err
	}
	analysisRef = domain.Ref{Type: "branch", Name: scan.Branch}
	if scan.PullRequest != "" {
		analysisRef = domain.Ref{Type: "pull_request", Key: scan.PullRequest}
	}
	issues, err := client.Issues(ctx, cfg.ProjectKey, analysisRef)
	if err != nil {
		return result, err
	}
	if cfg.StrictLines {
		issues = strict(issues, diff.Files)
	}
	result = domain.ScanResult{Provider: cfg.Provider, Source: repo.Source(), Target: target.Domain(), Snapshot: snapshot.Domain(), Diff: diff.Summary, QualityGate: gate, Issues: issues, TemporaryBranch: scan.Branch, PullRequest: scan.PullRequest, Passed: gate.Status != "ERROR" && len(issues) == 0, VerboseLog: verboseLog}
	if keep {
		result.TemporaryPath = workspace.Path
	}
	return result, nil
}

func (s Service) Doctor(ctx context.Context, request DoctorRequest) domain.DoctorResult {
	result := domain.DoctorResult{Checks: []domain.DoctorCheck{}}
	add := func(name string, err error) bool {
		if err == nil {
			result.Checks = append(result.Checks, domain.DoctorCheck{Name: name, Status: domain.CheckOK, Message: "ready"})
			return true
		}
		result.Checks = append(result.Checks, domain.DoctorCheck{Name: name, Status: domain.CheckFail, Message: errs.Redact(err.Error()), Remediation: remediation(err)})
		return false
	}
	repo, err := gitops.Discover(ctx, request.Path)
	if !add("Git repository", err) {
		return result
	}
	if file, _, snapshotErr := s.source().Snapshot(); snapshotErr == nil && (len(file.Orgs) > 0 || request.Config.Org != "") {
		org, source, orgErr := s.resolveOrg(ctx, repo.Root, request.Config.Org)
		if !add("Org", orgErr) {
			return result
		}
		result.Checks[len(result.Checks)-1].Message = fmt.Sprintf("%s (%s)", org.Name, source)
		_, tokenErr := credentials.Resolve(org.Token, s.credentialsStore())
		if !add("Token", tokenErr) {
			return result
		}
	}
	cfg, err := s.resolveConfig(ctx, repo.Root, request.Config)
	if !add("Configuration", err) {
		return result
	}
	if !add("Analysis request", validateScanRequest(request.Config)) {
		return result
	}
	target, localDiff, err := targetFor(ctx, repo, cfg.Target)
	targetName := target.Name
	if localDiff {
		targetName = "local HEAD"
	}
	if !add("Target "+targetName, err) {
		return result
	}
	client := sonar.New(cfg)
	analysisRef := domain.Ref{Type: "branch"}
	if cfg.PullRequest != "" {
		analysisRef = domain.Ref{Type: "pull_request", Key: cfg.PullRequest}
	}
	candidate, discovered := projectCandidate(repo.Root, cfg.ProjectKey)
	resolvedProject, checkErr := client.Check(ctx, candidate, analysisRef)
	if checkErr != nil && discovered {
		checkErr = errs.New(errs.Config, "could not discover Sonar project from directory "+filepath.Base(repo.Root), "Pass --project, set SONAR_PROJECT_KEY, or add sonar.projectKey to root sonar-project.properties.", checkErr)
	}
	if !add("Sonar "+string(cfg.Provider), checkErr) {
		return result
	}
	cfg.ProjectKey = resolvedProject
	_, err = scanner.Detect(repo.Root, cfg)
	if !add("Analysis runner", err) {
		return result
	}
	result.Ready = true
	return result
}

func validateScanRequest(request config.Request) error {
	if strings.TrimSpace(request.PullRequest) != "" && strings.TrimSpace(request.Target) == "" {
		return errs.New(errs.Config, "pull request analysis requires --target", "Pass --target with --pr.", nil)
	}
	return nil
}

func targetFor(ctx context.Context, repo *gitops.Repository, supplied string) (gitops.Target, bool, error) {
	if supplied == "" {
		target, hasRemoteTarget, err := repo.LocalTarget(ctx)
		return target, !hasRemoteTarget, err
	}
	target, err := repo.ResolveTarget(ctx, supplied)
	return target, false, err
}

func strict(issues []domain.Issue, files []domain.FileDiff) []domain.Issue {
	retained := make([]domain.Issue, 0, len(issues))
	for _, issue := range issues {
		if gitops.Intersects(issue, files) {
			retained = append(retained, issue)
		}
	}
	return retained
}

func projectCandidate(root, explicit string) (string, bool) {
	if explicit != "" {
		return explicit, false
	}
	return discoverProjectCandidate(root), true
}

// resolveOrDiscoverProjectKey mirrors projectCandidate's discovery fallback
// for query-surface callers (overview/issues/security/profile/rule), which
// resolve a project key via config.ResolveProjectKey's env/properties
// precedence instead of Scan/Doctor's config.Config-based one. When root is
// "" (a query invoked with no filesystem context, e.g. an MCP call with no
// Path), there is nothing local to discover from, so ResolveProjectKey's
// original error is returned unchanged.
func resolveOrDiscoverProjectKey(root, explicit string) (key string, discovered bool, err error) {
	if key, err = config.ResolveProjectKey(root, explicit); err == nil {
		return key, false, nil
	}
	if root == "" {
		return "", false, err
	}
	return discoverProjectCandidate(root), true, nil
}
func cleanup(primary, secondary error) error {
	if primary != nil {
		return fmt.Errorf("%w; local cleanup: %s", primary, errs.Redact(secondary.Error()))
	}
	return secondary
}
func remediation(err error) string {
	var typed *errs.Error
	if errors.As(err, &typed) {
		return typed.Remediation
	}
	return ""
}
func first(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
func CanonicalDirectory(path string) (string, error) {
	clean, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(clean)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", clean)
	}
	return clean, nil
}
