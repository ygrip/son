package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/orgconfig"
	"github.com/ygrip/son/internal/orgresolve"
	"github.com/ygrip/son/internal/projectbind"
)

// orgBind creates .son.toml in the current directory, binding it to a
// configured organization. It is never created automatically by `son org
// add` — binding is opt-in and exists only to make repo-specific routing
// deterministic.
func orgBind(args []string, stdout, stderr io.Writer) int {
	name, rest, ok := shiftPositionalName(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: son org bind <name> [--dir <path>]")
		return 2
	}
	flags := flag.NewFlagSet("org bind", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "target directory (default: current directory)")
	if err := flags.Parse(rest); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son org bind <name> [--dir <path>]")
		return 2
	}
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	if _, ok := file.Org(name); !ok {
		return reportErr(orgNotFound(name), stderr)
	}
	target := dirOrCwd(*dir)
	if target == "" {
		fmt.Fprintln(stderr, "unable to resolve target directory")
		return 5
	}
	if err := projectbind.Save(target, projectbind.File{Org: name}); err != nil {
		return reportErr(err, stderr)
	}
	fmt.Fprintf(stdout, "✓ Bound this repository to organization %q\n", name)
	return 0
}

func orgUnbind(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("org unbind", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "target directory (default: current directory)")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son org unbind [--dir <path>]")
		return 2
	}
	target := dirOrCwd(*dir)
	if target == "" {
		fmt.Fprintln(stderr, "unable to resolve target directory")
		return 5
	}
	if err := projectbind.Remove(target); err != nil {
		return reportErr(err, stderr)
	}
	fmt.Fprintln(stdout, "✓ Unbound this repository")
	return 0
}

func orgCurrent(_ context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("org current", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dir := flags.String("dir", "", "target directory (default: current directory)")
	jsonOut := flags.Bool("json", false, "render JSON")
	if err := flags.Parse(args); err != nil {
		return flagExit(err)
	}
	if len(flags.Args()) != 0 {
		fmt.Fprintln(stderr, "usage: son org current [--dir <path>] [--json]")
		return 2
	}
	target := dirOrCwd(*dir)
	file, err := orgconfig.Load()
	if err != nil {
		return reportErr(err, stderr)
	}
	binding, _, _ := projectbind.Load(target)
	resolution, err := orgresolve.Resolve(file, "", binding.Org)
	if err != nil {
		return reportErr(err, stderr)
	}
	if *jsonOut {
		return jsonExit(stdout, stderr, struct {
			Name     string          `json:"name"`
			Provider domain.Provider `json:"provider"`
			URL      string          `json:"url"`
			Source   string          `json:"source"`
		}{Name: resolution.Org.Name, Provider: resolution.Org.Provider, URL: resolution.Org.URL, Source: resolution.Source})
	}
	fmt.Fprintf(stdout, "Org      %s\nProvider %s\nURL      %s\nSource   %s\n", resolution.Org.Name, resolution.Org.Provider, resolution.Org.URL, resolution.Source)
	return 0
}
