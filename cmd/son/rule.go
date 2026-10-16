package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/report"
)

func ruleCommand(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: son rule <get|search> ...")
		return 2
	}
	switch args[0] {
	case "get":
		return ruleGet(ctx, args[1:], stdout, stderr)
	case "search":
		return ruleSearch(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown rule subcommand %q\n", args[0])
		return 2
	}
}

func ruleGet(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	ruleKey, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son rule get <rule-key> [--org <name>] [--project <key>] [--dir <path>] [--json]")
		return 2
	}
	flags := flag.NewFlagSet("rule get", flag.ContinueOnError)
	flags.SetOutput(stderr)
	q := bindQueryFlags(flags)
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son rule get <rule-key> [--org <name>] [--project <key>] [--dir <path>] [--json]")
		return 2
	}
	rule, org, err := queryService().Rule(ctx, app.RuleRequest{Path: dirOrCwd(q.Dir), Org: q.Org, ProjectKey: q.ProjectKey, RuleKey: ruleKey})
	if err != nil {
		return reportQueryErr(err, q.JSON, stdout, stderr)
	}
	if q.JSON {
		return jsonEnvelopeExit(stdout, stderr, org, q.ProjectKey, rule)
	}
	report.Rule(stdout, rule)
	return 0
}

func ruleSearch(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	query, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, `usage: son rule search "<query>" [--language <lang>] [--org <name>] [--dir <path>] [--json]`)
		return 2
	}
	flags := flag.NewFlagSet("rule search", flag.ContinueOnError)
	flags.SetOutput(stderr)
	org := flags.String("org", "", "named organization from global config (son org list)")
	language := flags.String("language", "", "filter by language")
	dir := flags.String("dir", "", "target directory (default: current directory)")
	jsonOut := flags.Bool("json", false, "render JSON")
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, `usage: son rule search "<query>" [--language <lang>] [--org <name>] [--dir <path>] [--json]`)
		return 2
	}
	rules, orgName, err := queryService().RuleSearch(ctx, app.RuleSearchRequest{Path: dirOrCwd(*dir), Org: *org, Query: query, Language: *language})
	if err != nil {
		return reportQueryErr(err, *jsonOut, stdout, stderr)
	}
	if *jsonOut {
		return jsonEnvelopeExit(stdout, stderr, orgName, "", rules)
	}
	report.RuleSearchResults(stdout, rules)
	return 0
}
