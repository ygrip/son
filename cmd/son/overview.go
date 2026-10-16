package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/report"
)

func overviewCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("overview", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	bindRefFlags(flags, q)
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son overview [--org <name>] [--project <key>] [--branch <name>|--pr <key>] [--dir <path>] [--json]")
		return 2
	}
	result, org, err := queryService().Overview(ctx, app.OverviewRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey, Branch: q.Branch, PR: q.PR})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, result.Project, result)
	}
	report.Overview(stdout, org, result)
	return 0
}
