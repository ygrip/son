package scanner

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

type Project struct{ Root string }

type AnalysisRunner interface {
	CanHandle(Project) bool
	Prepare(context.Context, string) error
	Run(context.Context, Request) (Result, error)
}

type MavenRunner struct{ executable string }
type GradleRunner struct{ executable string }
type GenericScannerRunner struct{ executable string }

type Request struct {
	Config       config.Config
	Workspace    string
	SnapshotSHA  string
	SourceBranch string
	Target       string
	PullRequest  string
	RepoRoot     string
}

type Result struct{ MetadataPath, Branch, PullRequest, Output, Command string }

func Detect(root string, cfg config.Config) (AnalysisRunner, error) {
	mavenRoot := exists(filepath.Join(root, "pom.xml"))
	gradleRoot := exists(filepath.Join(root, "settings.gradle")) || exists(filepath.Join(root, "settings.gradle.kts")) || exists(filepath.Join(root, "build.gradle")) || exists(filepath.Join(root, "build.gradle.kts"))
	mode := cfg.Mode
	if mode == domain.ModeAuto {
		if mavenRoot && gradleRoot {
			return nil, errs.New(errs.Config, "both Maven and Gradle roots are present", "Pass --mode maven or --mode gradle explicitly.", nil)
		}
		switch {
		case mavenRoot:
			mode = domain.ModeMaven
		case gradleRoot:
			mode = domain.ModeGradle
		default:
			mode = domain.ModeGeneric
		}
	}
	switch mode {
	case domain.ModeMaven:
		executable, err := resolveExecutable(preferLocal(root, "mvnw", "mvnw.cmd", "mvn"))
		if err != nil {
			return nil, unavailable(err)
		}
		return MavenRunner{executable}, nil
	case domain.ModeGradle:
		executable, err := resolveExecutable(preferLocal(root, "gradlew", "gradlew.bat", "gradle"))
		if err != nil {
			return nil, unavailable(err)
		}
		return GradleRunner{executable}, nil
	case domain.ModeGeneric:
		executable := cfg.Scanner
		if executable == "" {
			executable = "sonar-scanner"
		}
		resolved, err := resolveExecutable(executable)
		if err != nil {
			return nil, unavailable(err)
		}
		return GenericScannerRunner{resolved}, nil
	default:
		return nil, errs.New(errs.Config, "unknown analysis runner mode", "Use --mode auto, maven, gradle, or generic.", nil)
	}
}

func (MavenRunner) CanHandle(project Project) bool {
	return exists(filepath.Join(project.Root, "pom.xml"))
}
func (GradleRunner) CanHandle(project Project) bool {
	return exists(filepath.Join(project.Root, "settings.gradle")) || exists(filepath.Join(project.Root, "settings.gradle.kts")) || exists(filepath.Join(project.Root, "build.gradle")) || exists(filepath.Join(project.Root, "build.gradle.kts"))
}
func (GenericScannerRunner) CanHandle(Project) bool                { return true }
func (MavenRunner) Prepare(context.Context, string) error          { return nil }
func (GradleRunner) Prepare(context.Context, string) error         { return nil }
func (GenericScannerRunner) Prepare(context.Context, string) error { return nil }

func (runner MavenRunner) Run(ctx context.Context, request Request) (Result, error) {
	return execute(ctx, runner.executable, domain.ModeMaven, request)
}
func (runner GradleRunner) Run(ctx context.Context, request Request) (Result, error) {
	return execute(ctx, runner.executable, domain.ModeGradle, request)
}
func (runner GenericScannerRunner) Run(ctx context.Context, request Request) (Result, error) {
	return execute(ctx, runner.executable, domain.ModeGeneric, request)
}

func execute(ctx context.Context, executable string, mode domain.Mode, request Request) (Result, error) {
	properties, ref, err := analysisProperties(request)
	if err != nil {
		return Result{}, err
	}
	metadataPath := filepath.Join(request.Workspace, ".son", "report-task.txt")
	if err := os.MkdirAll(filepath.Dir(metadataPath), 0o700); err != nil {
		return Result{}, errs.Wrap(errs.Local, "cannot create scanner metadata directory", "Check workspace permissions and retry.", err)
	}
	properties = append(properties, "sonar.scanner.metadataFilePath="+metadataPath)
	args := arguments(mode, request.Config.NoBuild, properties)
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = request.Workspace
	command.Env = append(os.Environ(), "SONAR_TOKEN="+request.Config.Token)
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if err != nil {
		return Result{}, errs.New(errs.Build, "analysis runner failed: "+errs.Redact(string(output)), "Fix build or scanner error and retry with --verbose for redacted logs.", err)
	}
	return Result{MetadataPath: metadataPath, Branch: ref.Name, PullRequest: ref.Key, Output: errs.Redact(string(output)), Command: errs.Redact(executable + " " + strings.Join(args, " "))}, nil
}

func analysisProperties(request Request) ([]string, domain.Ref, error) {
	properties := []string{"sonar.projectKey=" + request.Config.ProjectKey}
	ref := domain.Ref{}
	if request.PullRequest != "" {
		if request.SourceBranch == "" || request.Target == "" {
			return nil, ref, errs.New(errs.Config, "pull request analysis requires source and target branches", "Pass --target with --pr and run from a named source branch.", nil)
		}
		ref = domain.Ref{Type: "pull_request", Key: request.PullRequest}
		properties = append(properties,
			"sonar.pullrequest.key="+request.PullRequest,
			"sonar.pullrequest.branch="+request.SourceBranch,
			"sonar.pullrequest.base="+request.Target,
		)
	} else {
		branch, err := temporaryBranch(request.RepoRoot, request.Target)
		if err != nil {
			return nil, ref, errs.Wrap(errs.Local, "cannot create temporary branch name", "Retry the scan.", err)
		}
		ref = domain.Ref{Type: "branch", Name: branch}
		properties = append(properties, "sonar.branch.name="+branch)
	}
	properties = append(properties, "sonar.scm.revision="+request.SnapshotSHA)
	if request.Config.Provider == domain.ProviderServer {
		if request.PullRequest == "" {
			properties = append(properties, "sonar.newCode.referenceBranch="+request.Target)
		}
	} else {
		properties = append(properties, "sonar.organization="+request.Config.Organization)
		if request.PullRequest == "" {
			properties = append(properties, "sonar.branch.target="+request.Target)
		}
		if request.Config.HostURL.Hostname() == "sonarqube.us" {
			properties = append(properties, "sonar.region=us")
		}
	}
	return properties, ref, nil
}

func arguments(mode domain.Mode, noBuild bool, properties []string) []string {
	args := make([]string, 0, len(properties)+2)
	switch mode {
	case domain.ModeMaven:
		if !noBuild {
			args = append(args, "verify")
		}
		args = append(args, "org.sonarsource.scanner.maven:sonar-maven-plugin:sonar")
	case domain.ModeGradle:
		if !noBuild {
			args = append(args, "build")
		}
		args = append(args, "sonar")
	}
	for _, property := range properties {
		args = append(args, "-D"+property)
	}
	return args
}
func temporaryBranch(root, target string) (string, error) {
	sum := sha256.Sum256([]byte(root + "\x00" + target))
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	return fmt.Sprintf("son/local/%s/%s", hex.EncodeToString(sum[:])[:12], hex.EncodeToString(id)), nil
}
func unavailable(err error) error {
	return errs.Wrap(errs.Build, "required analysis runner executable is unavailable", "Install required build tool or provide --scanner for generic mode.", err)
}
func exists(path string) bool { _, err := os.Stat(path); return err == nil }
func preferLocal(root, unixLocal, windowsLocal, fallback string) string {
	local := unixLocal
	if runtime.GOOS == "windows" && windowsLocal != "" {
		local = windowsLocal
	}
	path := filepath.Join(root, local)
	if info, err := os.Stat(path); err == nil && isExecutableFile(info) {
		return path
	}
	return fallback
}
func resolveExecutable(path string) (string, error) {
	if strings.ContainsRune(path, os.PathSeparator) || strings.ContainsRune(path, '/') {
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		if !isExecutableFile(info) {
			return "", fmt.Errorf("%s is not executable", path)
		}
		return path, nil
	}
	return exec.LookPath(path)
}
func isExecutableFile(info os.FileInfo) bool {
	if info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}
