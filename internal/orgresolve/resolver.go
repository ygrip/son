// Package orgresolve implements Son's single org-resolution precedence,
// shared by every caller (CLI flags, project binding, MCP tool input):
// explicit --org > project-bound org > global default_org > actionable
// error.
package orgresolve

import (
	"fmt"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/orgconfig"
)

// Resolution is a resolved org plus which precedence tier supplied it.
type Resolution struct {
	Org    domain.OrgContext
	Source string // "flag" | "project" | "default"
}

// Resolve applies the precedence: explicitOrg, then projectBoundOrg, then
// file.DefaultOrg. An empty string at a given tier falls through to the
// next. Resolution fails with ORG_NOT_FOUND if a named org (explicit or
// project-bound) does not exist, or NO_DEFAULT_ORG if no tier supplies a
// name at all.
func Resolve(file orgconfig.File, explicitOrg, projectBoundOrg string) (Resolution, error) {
	if explicitOrg != "" {
		org, ok := file.Org(explicitOrg)
		if !ok {
			return Resolution{}, notFound(explicitOrg)
		}
		return Resolution{Org: org, Source: "flag"}, nil
	}
	if projectBoundOrg != "" {
		org, ok := file.Org(projectBoundOrg)
		if !ok {
			return Resolution{}, notFound(projectBoundOrg)
		}
		return Resolution{Org: org, Source: "project"}, nil
	}
	if file.DefaultOrg != "" {
		org, ok := file.Org(file.DefaultOrg)
		if !ok {
			return Resolution{}, notFound(file.DefaultOrg)
		}
		return Resolution{Org: org, Source: "default"}, nil
	}
	return Resolution{}, errs.NewCoded(errs.Config, errs.CodeNoDefaultOrg, "no organization specified and no default organization is set", "Run `son org default <name>` or pass --org.", nil)
}

func notFound(name string) error {
	return errs.NewCoded(errs.Config, errs.CodeOrgNotFound, fmt.Sprintf("organization %q does not exist", name), "Run `son org list`.", nil)
}
