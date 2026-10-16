package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/report"
)

func issuesCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("issues", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	bindRefFlags(flags, q)
	severity := flags.String("severity", "", "filter by severity")
	rule := flags.String("rule", "", "filter by rule key")
	status := flags.String("status", "", "filter by status; comma-separated OPEN,CONFIRMED,FALSE_POSITIVE,ACCEPTED,FIXED")
	newCode := flags.Bool("new-code", false, "only issues in Sonar's new code period")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son issues [--org <name>] [--project <key>] [--branch <name>|--pr <key>] [--severity <sev>] [--rule <key>] [--status <status,...>] [--new-code] [--dir <path>] [--json]")
		return 2
	}
	issues, org, err := queryService().Issues(ctx, app.IssuesRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey, Branch: q.Branch, PR: q.PR, Severity: *severity, Rule: *rule, Status: *status, NewCode: *newCode})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, q.ProjectKey, issues)
	}
	report.Issues(stdout, issues)
	return 0
}

func issueCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	key, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son issue <issue-key> [--org <name>] [--project <key>] [--dir <path>] [--json]")
		return 2
	}
	flags := flag.NewFlagSet("issue", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son issue <issue-key> [--org <name>] [--project <key>] [--dir <path>] [--json]")
		return 2
	}
	issue, org, err := queryService().Issue(ctx, app.IssueRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey, Key: key})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, q.ProjectKey, issue)
	}
	report.Issue(stdout, issue)
	return 0
}
