package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/credentials"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/orgconfig"
)

func orgRemove(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	name, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son org remove <name> [--yes]")
		return 2
	}
	flags := flag.NewFlagSet("org remove", flag.ContinueOnError)
	flags.SetOutput(stderr)
	yes := flags.Bool("yes", false, "skip confirmation")
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son org remove <name> [--yes]")
		return 2
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	if _, ok := file.Org(name); !ok {
		return reportErr(orgNotFound(name), stderr)
	}
	if !*yes {
		p := promptFromStdin(stdin, stdout)
		if !p.IsInteractive() {
			return reportErr(errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, "confirmation required; pass --yes when running non-interactively", "", nil), stderr)
		}
		confirmed, err := p.Confirm(fmt.Sprintf("Remove organization %q?", name), false)
		if err != nil {
			return reportErr(wrapPromptErr(err), stderr)
		}
		if !confirmed {
			fmt.Fprintln(stdout, "Cancelled.")
			return 0
		}
	}
	delete(file.Orgs, name)
	wasDefault := file.DefaultOrg == name
	if wasDefault {
		file.DefaultOrg = ""
	}
	if err := orgconfig.Save(file); err != nil {
		return reportErr(err, stderr)
	}
	fmt.Fprintf(stdout, "✓ Organization %q removed\n", name)
	if wasDefault {
		fmt.Fprintln(stdout, "No default organization is set. Run `son org default <name>`.")
	}
	reportSaved(stdout)
	return 0
}

func orgTest(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("org test", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) > 1 {
		fmt.Fprintln(stderr, "usage: son org test [name]")
		return 2
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	name := ""
	if len(flags.Args()) == 1 {
		name = flags.Args()[0]
	} else {
		name = file.DefaultOrg
		if name == "" {
			return reportErr(errs.NewCoded(errs.Config, errs.CodeNoDefaultOrg, "no default organization is set", "Run `son org default <name>` or pass a name.", nil), stderr)
		}
	}
	org, ok := file.Org(name)
	if !ok {
		return reportErr(orgNotFound(name), stderr)
	}
	token, err := credentials.Resolve(org.Token, credentialStore)
	if err != nil {
		return reportErr(err, stderr)
	}
	fmt.Fprintf(stdout, "Org                   %s\n", org.Name)
	fmt.Fprintf(stdout, "Provider              %s\n", org.Provider)
	if err := probeConnection(ctx, org, token, stdout); err != nil {
		return reportErr(err, stderr)
	}
	return 0
}
