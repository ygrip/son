package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/report"
)

func securityCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "issue" {
		return securityIssueCommand(ctx, args[1:], stdout, stderr)
	}
	flags := flag.NewFlagSet("security", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	bindRefFlags(flags, q)
	issuesOnly := flags.Bool("issues", false, "include only vulnerabilities")
	hotspotsOnly := flags.Bool("hotspots", false, "include only security hotspots")
	status := flags.String("status", "", "filter vulnerabilities by status; comma-separated OPEN,CONFIRMED,FALSE_POSITIVE,ACCEPTED,FIXED")
	newCode := flags.Bool("new-code", false, "only vulnerabilities/hotspots in Sonar's new code period")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son security [--org <name>] [--project <key>] [--branch <name>|--pr <key>] [--issues] [--hotspots] [--status <status,...>] [--new-code] [--dir <path>] [--json]")
		return 2
	}
	result, org, err := queryService().Security(ctx, app.SecurityRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey, Branch: q.Branch, PR: q.PR, Issues: *issuesOnly, Hotspots: *hotspotsOnly, Status: *status, NewCode: *newCode})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, result.Project, result)
	}
	report.Security(stdout, result)
	return 0
}

func securityIssueCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	key, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son security issue <key> [--org <name>] [--project <key>] [--dir <path>] [--json]")
		return 2
	}
	flags := flag.NewFlagSet("security issue", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son security issue <key> [--org <name>] [--project <key>] [--dir <path>] [--json]")
		return 2
	}
	issue, org, err := queryService().SecurityIssue(ctx, app.SecurityIssueRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey, Key: key})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, q.ProjectKey, issue)
	}
	report.SecurityIssue(stdout, issue)
	return 0
}

func hotspotCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	key, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son hotspot <key> [--org <name>] [--dir <path>] [--json]")
		return 2
	}
	flags := flag.NewFlagSet("hotspot", flag.ContinueOnError)
	flags.SetOutput(stderr)
	org := flags.String("org", "", "named organization from global config (son org list)")
	dir := flags.String("dir", "", "target directory (default: current directory)")
	jsonOut := flags.Bool("json", false, "render JSON")
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son hotspot <key> [--org <name>] [--dir <path>] [--json]")
		return 2
	}
	hotspot, orgName, err := queryService().Hotspot(ctx, app.HotspotRequest{Path: dirOrCwd(*dir), Org: *org, Key: key})
	if err != nil {
		return reportQueryErr(err, *jsonOut, stdout, stderr)
	}
	if *jsonOut {
		return jsonEnvelopeExit(stdout, stderr, orgName, "", hotspot)
	}
	report.Hotspot(stdout, hotspot)
	return 0
}
