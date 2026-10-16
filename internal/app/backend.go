package app

import (
	"fmt"
	"net/url"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/sonar"
	"github.com/ygrip/son/internal/sonar/cloud"
	"github.com/ygrip/son/internal/sonar/server"
)

// newBackend picks the Server or Cloud sonar.Backend adapter for org. It is
// the single composition point that knows about both concrete adapters, so
// internal/sonar never imports internal/sonar/server or
// internal/sonar/cloud (which would be a cycle, since both of those import
// internal/sonar for the Backend interface).
func newBackend(org domain.OrgContext, token string) (sonar.Backend, error) {
	base, err := url.Parse(org.URL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q has an invalid URL %q", org.Name, org.URL), "Run `son org edit` to fix it.", err)
	}
	switch org.Provider {
	case domain.ProviderCloud:
		return cloud.New(base, token, org), nil
	case domain.ProviderServer:
		return server.New(base, token, org), nil
	default:
		return nil, errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q has an invalid provider %q", org.Name, org.Provider), "Run `son org edit` to fix it.", nil)
	}
}
