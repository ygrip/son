package app

import (
	"context"
	"os"
	"time"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/sonar"
	"github.com/ygrip/son/internal/sonarcache"
)

// capabilitiesTTL bounds how long a cached Capabilities probe is trusted
// before Security falls back to a live probe. The cache is TTL-only.
const capabilitiesTTL = time.Hour

// cacheDisabled reports whether the on-disk cache should be bypassed for
// this call — either the caller asked explicitly (--no-cache) or the
// SON_NO_CACHE environment variable is set.
func cacheDisabled(explicit bool) bool {
	return explicit || os.Getenv("SON_NO_CACHE") == "1"
}

// capabilitiesCached returns backend's capabilities, serving a cached probe
// when one exists and is within capabilitiesTTL. A cache miss, expiry, or
// disabled cache all fall through to a live probe.
func (s Service) capabilitiesCached(ctx context.Context, backend sonar.Backend, orgName string) (domain.Capabilities, error) {
	if s.Cache != nil {
		if entry, ok, err := s.Cache.Capabilities(orgName, capabilitiesTTL); err == nil && ok {
			return entry.Capabilities, nil
		}
	}
	capabilities, err := backend.Capabilities(ctx)
	if err != nil {
		return domain.Capabilities{}, err
	}
	if s.Cache != nil {
		_ = s.Cache.PutCapabilities(orgName, sonarcache.CapabilitiesEntry{Capabilities: capabilities, FetchedAt: time.Now()})
	}
	return capabilities, nil
}

// profileRulesCached returns a cached rule list for orgName/profileKey only
// if a live ProfileMetadata call confirms the cached UpdateMarker is still
// current — correctness must never depend on stale cache data (§23), so a
// cached entry is never trusted without that live check.
func (s Service) profileRulesCached(ctx context.Context, backend sonar.Backend, orgName, profileKey string) ([]domain.RuleSummary, bool) {
	if s.Cache == nil {
		return nil, false
	}
	cached, ok, err := s.Cache.ProfileRules(orgName, profileKey)
	if err != nil || !ok || cached.UpdateMarker == "" {
		return nil, false
	}
	_, liveMarker, err := backend.ProfileMetadata(ctx, profileKey)
	if err != nil || liveMarker == "" || liveMarker != cached.UpdateMarker {
		return nil, false
	}
	return cached.Rules, true
}

func (s Service) putProfileRulesCache(orgName, profileKey string, rules []domain.RuleSummary, marker string) {
	if s.Cache == nil || marker == "" {
		return
	}
	_ = s.Cache.PutProfileRules(orgName, profileKey, sonarcache.ProfileRulesEntry{Rules: rules, UpdateMarker: marker, FetchedAt: time.Now()})
}
