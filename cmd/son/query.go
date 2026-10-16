package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ygrip/son/internal/app"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/report"
	"github.com/ygrip/son/internal/sonarcache"
)

// queryFlags is the flag set shared by every read-only query command
// (overview, issues, security, profile, rule): --org routes to a named
// connection, --project overrides automatic project resolution, --dir
// targets a directory other than cwd, --json switches to the stable
// Envelope JSON contract.
type queryFlags struct {
	Org        string
	ProjectKey string
	Branch     string
	PR         string
	Dir        string
	JSON       bool
}

// bindQueryFlags registers the common --org/--project/--dir/--json flags on
// flags. Callers that also accept --branch/--pr call bindRefFlags too.
func bindQueryFlags(flags *flag.FlagSet) *queryFlags {
	var q queryFlags
	flags.StringVar(&q.Org, "org", "", "named organization from global config (son org list)")
	flags.StringVar(&q.ProjectKey, "project", "", "Sonar project key")
	flags.StringVar(&q.Dir, "dir", "", "target directory (default: current directory)")
	flags.BoolVar(&q.JSON, "json", false, "render JSON")
	return &q
}

func bindRefFlags(flags *flag.FlagSet, q *queryFlags) {
	flags.StringVar(&q.Branch, "branch", "", "branch name")
	flags.StringVar(&q.PR, "pr", "", "pull request key/number")
}

// queryService returns an app.Service wired to the on-disk profile/rule
// cache (Phase 10) at its default OS cache directory. Opening the cache
// directory is best-effort: a failure (e.g. no writable cache dir) leaves
// Cache nil, which every Service query method already treats as "caching
// disabled" — a query command must never fail because the cache couldn't
// be opened.
func queryService() app.Service {
	root, err := sonarcache.DefaultRoot()
	if err != nil {
		return app.Service{}
	}
	store, err := sonarcache.Open(root)
	if err != nil {
		return app.Service{}
	}
	return app.Service{Cache: store}
}

// cwdOrEmpty returns the current directory, or "" on failure. Query
// commands use it as their Path so project binding (.son.toml) and root
// sonar-project.properties still apply when run inside a repository, while
// still working with no filesystem context at all if os.Getwd fails.
func cwdOrEmpty() string {
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}

// dirOrCwd resolves the effective target directory for a command: dir made
// absolute if given (via --dir), otherwise cwdOrEmpty(). This is how every
// query and org-binding command lets its target directory be overridden
// instead of always assuming the process's current working directory.
func dirOrCwd(dir string) string {
	if dir == "" {
		return cwdOrEmpty()
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

// reportQueryErr renders err either as the stable JSON error envelope or as
// redacted human text, matching whichever mode the command was run in.
func reportQueryErr(err error, jsonOut bool, stdout, stderr io.Writer) int {
	if jsonOut {
		if writeErr := report.WriteError(stdout, err); writeErr != nil {
			fmt.Fprintln(stderr, writeErr)
			return 5
		}
		return errs.ExitCode(err)
	}
	fmt.Fprintln(stderr, errs.Redact(err.Error()))
	return errs.ExitCode(err)
}

func jsonEnvelopeExit(stdout, stderr io.Writer, org, project string, data any) int {
	if err := report.WriteEnvelope(stdout, org, project, data); err != nil {
		fmt.Fprintln(stderr, err)
		return 5
	}
	return 0
}
