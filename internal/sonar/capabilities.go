package sonar

import (
	"context"
	"net/url"
	"strings"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonar/transport"
)

// ProbeCapabilities detects what a Sonar instance actually supports via
// direct endpoint probes rather than a
// user-declared edition. project is used only to scope the branch/PR
// analysis probes; when empty (no resolvable project yet, e.g. `son org
// test` against a brand-new org) those two fields report "unknown" instead
// of a possibly-wrong "false".
func ProbeCapabilities(ctx context.Context, t *transport.Transport, provider domain.Provider, project string) (domain.Capabilities, error) {
	caps := domain.Capabilities{Provider: provider, APIGeneration: "v1", BranchAnalysis: "unknown", PullRequestAnalysis: "unknown"}

	if _, err := t.Get(ctx, "api/authentication/validate", url.Values{"format": {"json"}}); err != nil {
		return caps, errs.NewCoded(errs.API, errs.CodeAuthFailed, "authentication check failed: "+errs.Redact(err.Error()), "Check the organization's token.", err)
	}

	if provider == domain.ProviderServer {
		if body, err := t.Get(ctx, "api/server/version", nil); err == nil {
			caps.ServerVersion = strings.TrimSpace(string(body))
		}
	}

	if project != "" {
		caps.BranchAnalysis = probeTristate(ctx, t, "api/project_branches/list", url.Values{"project": {project}})
		caps.PullRequestAnalysis = probeTristate(ctx, t, "api/project_pull_requests/list", url.Values{"project": {project}})
	}

	caps.SecurityHotspots = probeOK(ctx, t, "api/hotspots/search", url.Values{"ps": {"1"}})
	caps.QualityProfilesAPI = probeOK(ctx, t, "api/qualityprofiles/search", url.Values{"ps": {"1"}})
	caps.RulesAPI = probeOK(ctx, t, "api/rules/search", url.Values{"ps": {"1"}})

	return caps, nil
}

func probeOK(ctx context.Context, t *transport.Transport, endpoint string, query url.Values) bool {
	_, err := t.Get(ctx, endpoint, query)
	return err == nil
}

// probeTristate returns "true"/"false" when the probe conclusively answers
// (2xx or 404), or "unknown" for any other failure (auth, network,
// unexpected status) so callers never mistake an inconclusive check for an
// authoritative "unsupported".
func probeTristate(ctx context.Context, t *transport.Transport, endpoint string, query url.Values) string {
	_, err := t.Get(ctx, endpoint, query)
	if err == nil {
		return "true"
	}
	if strings.Contains(err.Error(), "HTTP 404") {
		return "false"
	}
	return "unknown"
}
