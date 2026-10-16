package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/ygrip/son/internal/credentials"
	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/ipc"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/report"
)

func orgCommand(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: son org <list|show|default|setup|edit|remove|test|bind|unbind|current> ...")
		return 2
	}
	switch args[0] {
	case "list":
		return orgList(args[1:], stdout, stderr)
	case "show":
		return orgShow(args[1:], stdout, stderr)
	case "default":
		return orgDefault(args[1:], stdout, stderr)
	case "setup":
		return orgSetup(ctx, args[1:], stdin, stdout, stderr)
	case "edit":
		return orgEdit(ctx, args[1:], stdin, stdout, stderr)
	case "remove":
		return orgRemove(args[1:], stdin, stdout, stderr)
	case "test":
		return orgTest(ctx, args[1:], stdout, stderr)
	case "bind":
		return orgBind(args[1:], stdout, stderr)
	case "unbind":
		return orgUnbind(args[1:], stdout, stderr)
	case "current":
		return orgCurrent(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown org subcommand %q\n", args[0])
		return 2
	}
}

func orgList(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("org list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOut := flags.Bool("json", false, "render JSON")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	names := file.OrgNames()
	entries := make([]domain.OrgListEntry, 0, len(names))
	for _, name := range names {
		org, _ := file.Org(name)
		status := "ready"
		if !tokenAvailable(org.Token) {
			status = "token missing"
		}
		entries = append(entries, domain.OrgListEntry{
			Name:     name,
			Provider: org.Provider,
			URL:      org.URL,
			Default:  name == file.DefaultOrg,
			Status:   status,
		})
	}
	if *jsonOut {
		return jsonExit(stdout, stderr, entries)
	}
	if len(entries) == 0 {
		fmt.Fprintln(stdout, "No organizations configured. Run `son org setup <name>`.")
		return 0
	}
	writer := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "NAME\tPROVIDER\tURL\tDEFAULT\tSTATUS")
	for _, entry := range entries {
		defaultMark := ""
		if entry.Default {
			defaultMark = "✓"
		}
		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\n", entry.Name, entry.Provider, entry.URL, defaultMark, entry.Status)
	}
	return finishTabwriter(writer, stderr)
}

func orgShow(args []string, stdout, stderr io.Writer) int {
	name, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son org show <name> [--json]")
		return 2
	}
	flags := flag.NewFlagSet("org show", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOut := flags.Bool("json", false, "render JSON")
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son org show <name> [--json]")
		return 2
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	org, ok := file.Org(name)
	if !ok {
		return reportErr(orgNotFound(name), stderr)
	}
	show := domain.OrgShow{
		Name:         org.Name,
		Provider:     org.Provider,
		URL:          org.URL,
		Organization: org.Organization,
		Token:        tokenShow(org.Token),
		Default:      name == file.DefaultOrg,
	}
	if *jsonOut {
		return jsonExit(stdout, stderr, show)
	}
	fmt.Fprintf(stdout, "Name         %s\nProvider     %s\nURL          %s\n", show.Name, show.Provider, show.URL)
	if show.Organization != "" {
		fmt.Fprintf(stdout, "Organization %s\n", show.Organization)
	}
	fmt.Fprintf(stdout, "Token        %s (%s)\n", show.Token.Reference, show.Token.Type)
	availability := "unavailable"
	if show.Token.Available {
		availability = "available"
	}
	fmt.Fprintf(stdout, "             %s\n", availability)
	fmt.Fprintf(stdout, "Default      %t\n", show.Default)
	return 0
}

func orgDefault(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("org default", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 1 {
		fmt.Fprintln(stderr, "usage: son org default <name>")
		return 2
	}
	name := flags.Args()[0]
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	if _, ok := file.Org(name); !ok {
		return reportErr(orgNotFound(name), stderr)
	}
	file.DefaultOrg = name
	if err := orgconfig.Save(file); err != nil {
		return reportErr(err, stderr)
	}
	reportSaved(stdout)
	fmt.Fprintf(stdout, "✓ Default organization changed to %q\n", name)
	return 0
}

// credentialStore is the OS credential store used by org commands. Tests
// swap it for an in-memory fake so they never touch the real OS keychain.
var credentialStore credentials.Store = credentials.OSStore()

func orgNotFound(name string) error {
	return errs.NewCoded(errs.Config, errs.CodeOrgNotFound, fmt.Sprintf("organization %q does not exist", name), "Run `son org list`.", nil)
}

// tokenAvailable reports whether ref's secret can currently be resolved,
// including keychain-backed tokens via the OS credential store.
func tokenAvailable(ref domain.TokenRef) bool {
	return credentials.Available(ref, credentialStore)
}

func tokenShow(ref domain.TokenRef) domain.OrgShowToken {
	return domain.OrgShowToken{Type: ref.Type, Reference: credentials.Reference(ref), Available: tokenAvailable(ref)}
}

func jsonExit(stdout, stderr io.Writer, value any) int {
	if err := report.JSON(stdout, value); err != nil {
		fmt.Fprintln(stderr, err)
		return 5
	}
	return 0
}

func reportErr(err error, stderr io.Writer) int {
	fmt.Fprintln(stderr, errs.Redact(err.Error()))
	return errs.ExitCode(err)
}

func reportSaved(stdout io.Writer) {
	fmt.Fprintln(stdout, "✓ Configuration saved")
	if notified, err := ipc.NotifyAll(ipc.ReloadConfig); err == nil && notified > 0 {
		fmt.Fprintln(stdout, "✓ Running Son process reloaded configuration")
	}
}

func finishTabwriter(writer *tabwriter.Writer, stderr io.Writer) int {
	if err := writer.Flush(); err != nil {
		fmt.Fprintln(stderr, err)
		return 5
	}
	return 0
}
