package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/ipc"
	"github.com/ygrip/son/internal/orgconfig"
)

func configCommand(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: son config <path|show|validate> ...")
		return 2
	}
	switch args[0] {
	case "path":
		return configPath(args[1:], stdout, stderr)
	case "show":
		return configShow(args[1:], stdout, stderr)
	case "validate":
		return configValidate(args[1:], stdout, stderr)
	case "reload":
		return configReload(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown config subcommand %q\n", args[0])
		return 2
	}
}

func configPath(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: son config path")
		return 2
	}
	path, err := orgconfig.Path()
	if err != nil {
		return reportErr(err, stderr)
	}
	fmt.Fprintln(stdout, path)
	return 0
}

func configShow(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("config show", flag.ContinueOnError)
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
	orgs := make([]domain.OrgShow, 0, len(names))
	for _, name := range names {
		org, _ := file.Org(name)
		orgs = append(orgs, domain.OrgShow{
			Name:         org.Name,
			Provider:     org.Provider,
			URL:          org.URL,
			Organization: org.Organization,
			Token:        tokenShow(org.Token),
			Default:      name == file.DefaultOrg,
		})
	}
	if *jsonOut {
		return jsonExit(stdout, stderr, struct {
			DefaultOrg string           `json:"defaultOrg,omitempty"`
			Orgs       []domain.OrgShow `json:"orgs"`
		}{DefaultOrg: file.DefaultOrg, Orgs: orgs})
	}
	if file.DefaultOrg != "" {
		fmt.Fprintf(stdout, "Default organization: %s\n\n", file.DefaultOrg)
	} else {
		fmt.Fprintln(stdout, "Default organization: (none)")
		fmt.Fprintln(stdout)
	}
	if len(orgs) == 0 {
		fmt.Fprintln(stdout, "No organizations configured. Run `son org setup <name>`.")
		return 0
	}
	for _, org := range orgs {
		fmt.Fprintf(stdout, "%s  %s  %s\n", org.Name, org.Provider, org.URL)
	}
	return 0
}

func configValidate(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: son config validate")
		return 2
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	fmt.Fprintln(stdout, "Configuration is valid.")
	if file.DefaultOrg != "" {
		fmt.Fprintf(stdout, "Default organization: %s\n", file.DefaultOrg)
	}
	fmt.Fprintf(stdout, "Organizations: %d\n", len(file.Orgs))
	return 0
}

func configReload(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: son config reload")
		return 2
	}
	notified, err := ipc.NotifyAll(ipc.ReloadConfig)
	if err != nil {
		return reportErr(errs.NewCoded(errs.Local, errs.CodeConfigReloadFailed, err.Error(), "", err), stderr)
	}
	if notified == 0 {
		fmt.Fprintln(stdout, "No running Son process found; nothing to reload.")
		return 0
	}
	fmt.Fprintf(stdout, "✓ Reloaded configuration in %d running Son process(es)\n", notified)
	return 0
}
