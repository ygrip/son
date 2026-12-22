package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/configstore"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/hook"
	"github.com/ygrip/son/internal/ipc"
	mcpserver "github.com/ygrip/son/internal/mcp"
	"github.com/ygrip/son/internal/mcpconfig"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/report"
)

var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

func versionString() string {
	v := Version
	if v == "" || v == "dev" {
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
	}
	if v == "" {
		v = "dev"
	}
	var meta []string
	if Commit != "" {
		meta = append(meta, Commit)
	}
	if Date != "" {
		meta = append(meta, Date)
	}
	if len(meta) == 0 {
		return v
	}
	return fmt.Sprintf("%s (%s)", v, strings.Join(meta, ", "))
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, versionString())
		return 0
	case "scan":
		return scan(ctx, args[1:], stdout, stderr)
	case "doctor":
		return doctor(ctx, args[1:], stdout, stderr)
	case "hook":
		return hookCommand(ctx, args[1:], stdout, stderr)
	case "org":
		return orgCommand(ctx, args[1:], stdin, stdout, stderr)
	case "config":
		return configCommand(args[1:], stdout, stderr)
	case "overview":
		return overviewCommand(ctx, args[1:], stdout, stderr)
	case "issues":
		return issuesCommand(ctx, args[1:], stdout, stderr)
	case "issue":
		return issueCommand(ctx, args[1:], stdout, stderr)
	case "security":
		return securityCommand(ctx, args[1:], stdout, stderr)
	case "hotspot":
		return hotspotCommand(ctx, args[1:], stdout, stderr)
	case "profile":
		return profileCommand(ctx, args[1:], stdout, stderr)
	case "rule":
		return ruleCommand(ctx, args[1:], stdout, stderr)
	case "skill":
		return skillCommand(args[1:], stdout, stderr)
	case "mcp":
		if len(args) > 1 && args[1] == "install" {
			return installMCP(args[2:], stdout, stderr)
		}
		return runMCP(ctx, args[1:], stderr)
	case "help", "--help", "-h":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		usage(stderr)
		return 2
	}
}
func scan(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags, request := configFlags("scan", stderr)
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	path := currentPath(flags.Args(), stderr)
	if path == "" {
		return 2
	}
	result, err := app.Service{}.Scan(ctx, app.ScanRequest{Path: path, Config: request()})
	if err != nil {
		fmt.Fprintln(stderr, errs.Redact(err.Error()))
		return errs.ExitCode(err)
	}
	if request().JSON {
		if err := report.JSON(stdout, result); err != nil {
			fmt.Fprintln(stderr, err)
			return 5
		}
	} else {
		report.Scan(stdout, result)
	}
	if request().Output != "" {
		if err := report.WriteJSONFile(request().Output, result); err != nil {
			fmt.Fprintln(stderr, err)
			return 5
		}
	}
	if result.VerboseLog != "" {
		fmt.Fprintln(stderr, result.VerboseLog)
	}
	if result.Passed {
		return 0
	}
	return 1
}
func doctor(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags, request := configFlags("doctor", stderr)
	dir := flags.String("dir", "", "repository directory")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if *dir != "" && len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "cannot use --dir with repository path")
		return 2
	}
	path := currentPath(flags.Args(), stderr)
	if *dir != "" {
		path = currentPath([]string{*dir}, stderr)
	}
	if path == "" {
		return 2

	}
	result := app.Service{}.Doctor(ctx, app.DoctorRequest{Path: path, Config: request()})
	if request().JSON {
		if err := report.JSON(stdout, result); err != nil {
			fmt.Fprintln(stderr, err)
			return 5
		}
	} else {
		report.Doctor(stdout, result)
	}
	if result.Ready {
		return 0
	}
	return 2
}
func hookCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "install" && args[1] == "--help" {
		fmt.Fprintln(stdout, "usage: son hook install pre-push [--target <branch>] [--only-branch <glob>] [repository]")
		return 0
	}
	if len(args) < 2 || args[0] != "install" || args[1] != "pre-push" {
		fmt.Fprintln(stderr, "usage: son hook install pre-push [--target <branch>] [--only-branch <glob>] [repository]")
		return 2
	}
	flags := flag.NewFlagSet("hook install pre-push", flag.ContinueOnError)
	flags.SetOutput(stderr)
	target := flags.String("target", "", "optional target branch")
	onlyBranch := flags.String("only-branch", "", "only run when pushed branch matches this glob")
	if err := flags.Parse(args[2:]); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) > 1 {
		fmt.Fprintln(stderr, "usage: son hook install pre-push [--target <branch>] [--only-branch <glob>] [repository]")
		return 2
	}
	repository := currentPath(flags.Args(), stderr)
	if repository == "" {
		return 2
	}
	path, err := hook.InstallPrePush(ctx, repository, *target, *onlyBranch)
	if err != nil {
		fmt.Fprintln(stderr, errs.Redact(err.Error()))
		return errs.ExitCode(err)
	}
	fmt.Fprintf(stdout, "Installed non-overwriting pre-push hook: %s\n", path)
	return 0
}
func runMCP(ctx context.Context, args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	flags.SetOutput(stderr)

	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "mcp accepts no positional arguments")
		return 2
	}
	configPath, err := orgconfig.Path()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 5
	}
	store, err := configstore.New(configPath)
	if err != nil {
		fmt.Fprintln(stderr, errs.Redact(err.Error()))
		return errs.ExitCode(err)
	}
	endpoint, err := ipc.DefaultEndpoint()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 5
	}
	ipcCtx, cancelIPC := context.WithCancel(ctx)
	defer cancelIPC()
	ipcServer, err := ipc.Serve(ipcCtx, store, endpoint, cancelIPC)
	if err != nil {
		fmt.Fprintln(stderr, errs.Redact(err.Error()))
		return errs.ExitCode(err)
	}
	defer ipcServer.Close()
	removeEntry, err := ipc.Register(ipc.Entry{PID: os.Getpid(), Endpoint: endpoint, StartedAt: time.Now()})
	if err != nil {
		fmt.Fprintln(stderr, errs.Redact(err.Error()))
		return errs.ExitCode(err)
	}
	defer removeEntry()
	service := app.Service{Source: app.NewStoreSource(store)}
	if err := mcpserver.Run(ctx, service); err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, io.EOF) && !strings.HasSuffix(err.Error(), ": EOF") {
		fmt.Fprintln(stderr, errs.Redact(err.Error()))
		return errs.ExitCode(err)
	}
	return 0
}
func installMCP(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("mcp install", flag.ContinueOnError)
	flags.SetOutput(stderr)
	client := flags.String("client", "auto", "auto, codex, or claude")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son mcp install [--client auto|codex|claude]")
		return 2
	}
	binary, err := os.Executable()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 5
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 5
	}
	results, err := mcpconfig.Install(binary, home, *client)
	if err != nil {
		fmt.Fprintln(stderr, errs.Redact(err.Error()))
		return errs.ExitCode(err)
	}
	for _, result := range results {
		fmt.Fprintf(stdout, "%s: %s (%s)\n", result.Client, result.Message, result.Path)
	}
	return 0
}
func configFlags(name string, stderr io.Writer) (*flag.FlagSet, func() config.Request) {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	var request config.Request
	flags.StringVar(&request.Org, "org", "", "named organization from global config (son org list)")
	flags.StringVar(&request.Provider, "provider", "", "auto, server, or cloud")
	flags.StringVar(&request.Organization, "organization", "", "SonarQube Cloud organization")
	flags.StringVar(&request.ProjectKey, "project", "", "Sonar project key or unique project name")
	flags.StringVar(&request.Target, "target", "", "optional target branch; default uses local unpushed changes")
	flags.StringVar(&request.PullRequest, "pr", "", "pull request key; requires --target")
	flags.StringVar(&request.Mode, "mode", "", "auto, maven, gradle, or generic")
	flags.StringVar(&request.Scanner, "scanner", "", "generic scanner executable")
	flags.StringVar(&request.Output, "output", "", "write detailed scan JSON to this file")
	flags.StringVar(&request.CETimeout, "ce-timeout", "", "how long to wait for the Sonar Compute Engine task to finish, e.g. 10m (default 5m)")
	flags.BoolVar(&request.StrictLines, "strict-lines", false, "retain only issues on added lines")
	flags.BoolVar(&request.NoBuild, "no-build", false, "skip Maven verify or Gradle build")
	flags.BoolVar(&request.Verbose, "verbose", false, "emit redacted runner logs")
	flags.BoolVar(&request.KeepTemp, "keep-temp", false, "preserve temporary workspace")
	flags.BoolVar(&request.JSON, "json", false, "render JSON")
	return flags, func() config.Request { return request }
}
func currentPath(args []string, stderr io.Writer) string {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "at most one repository path is allowed")
		return ""
	}
	path := "."
	if len(args) == 1 {
		path = args[0]
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return ""
	}
	return absolute
}
func flagExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}
func usage(writer io.Writer) {
	fmt.Fprint(writer, "Usage: son <command> [options] [path]\n\nCommands:\n  version\n  scan [--org <name>] [--pr <key> --target <branch>]\n  doctor [--org <name>] [--pr <key> --target <branch>] [--dir <path>]\n  hook install pre-push [--target <branch>] [--only-branch <glob>]\n  org list\n  org show <name> [--json]\n  org default <name>\n  org setup <name> [--non-interactive ...]\n  org edit <name> [--non-interactive ...]\n  org remove <name> [--yes]\n  org test [name]\n  org bind <name> [--dir <path>]\n  org unbind [--dir <path>]\n  org current [--dir <path>] [--json]\n  config path\n  config show [--json]\n  config validate\n  config reload\n  overview [--org <name>] [--project <key>] [--branch|--pr] [--dir <path>] [--json]\n  issues [--org <name>] [--project <key>] [--branch|--pr] [--severity] [--rule] [--status <status,...>] [--dir <path>] [--json]\n  issue <key> [--org <name>] [--project <key>] [--dir <path>] [--json]\n  security [--org <name>] [--project <key>] [--branch|--pr] [--issues] [--hotspots] [--status <status,...>] [--dir <path>] [--json]\n  security issue <key> [--org <name>] [--project <key>] [--dir <path>] [--json]\n  hotspot <key> [--org <name>] [--dir <path>] [--json]\n  profile list [--org <name>] [--dir <path>] [--json]\n  profile project [--org <name>] [--dir <path>] [--json]\n  profile export --project <key> [--language <lang>] [--org <name>] [--dir <path>] [--json]\n  rule get <rule-key> [--org <name>] [--project <key>] [--dir <path>] [--json]\n  rule search <query> [--language <lang>] [--org <name>] [--project <key>] [--dir <path>] [--json]\n  mcp\n  mcp install [--client auto|codex|claude]\n  skill <install|uninstall>\n")
}
