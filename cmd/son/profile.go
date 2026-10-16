package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/report"
)

func profileCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: son profile <list|project|export> ...")
		return 2
	}
	switch args[0] {
	case "list":
		return profileList(ctx, args[1:], stdout, stderr)
	case "project":
		return profileProject(ctx, args[1:], stdout, stderr)
	case "export":
		return profileExport(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown profile subcommand %q\n", args[0])
		return 2
	}
}

func profileList(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("profile list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	org := flags.String("org", "", "named organization from global config (son org list)")
	dir := flags.String("dir", "", "target directory (default: current directory)")
	jsonOut := flags.Bool("json", false, "render JSON")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son profile list [--org <name>] [--dir <path>] [--json]")
		return 2
	}
	profiles, orgName, err := queryService().ProfileList(ctx, app.ProfileListRequest{Path: dirOrCwd(*dir), Org: *org})
	if err != nil {
		return reportQueryErr(err, *jsonOut, stdout, stderr)
	}
	if *jsonOut {
		return jsonEnvelopeExit(stdout, stderr, orgName, "", profiles)
	}
	report.Profiles(stdout, profiles)
	return 0
}

func profileProject(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("profile project", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son profile project [--org <name>] [--project <key>] [--dir <path>] [--json]")
		return 2
	}
	profiles, org, err := queryService().ProjectProfiles(ctx, app.ProjectProfilesRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, q.ProjectKey, profiles)
	}
	report.Profiles(stdout, profiles)
	return 0
}

func profileExport(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("profile export", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	language := flags.String("language", "", "filter to one language")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son profile export --project <key> [--language <lang>] [--org <name>] [--dir <path>] [--json]")
		return 2
	}
	result, org, err := queryService().ProfileExport(ctx, app.ProfileExportRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey, Language: *language})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, result.Project, result)
	}
	report.Profiles(stdout, result.Profiles)
	return 0
}
