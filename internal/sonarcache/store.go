// Package sonarcache is an optional on-disk cache for quality-profile and
// rule metadata. It exists purely to skip
// expensive Sonar calls; correctness never depends on it — every read that
// is missing, expired, or corrupt is treated as a cache miss, never an
// error, so callers always have a live-fetch fallback.
package sonarcache

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/ygrip/son/internal/domain"
)

// DefaultRoot returns the OS-appropriate cache root (<UserCacheDir>/son).
func DefaultRoot() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "son"), nil
}

// Store is a filesystem-backed cache rooted at a directory laid out per
// §23: orgs/<org>/{capabilities.json, profiles/<profile-key>/{metadata.json,rules.json}}.
type Store struct {
	root string
}

// Open returns a Store rooted at root, creating it (0700) if needed.
func Open(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

// CapabilitiesEntry caches one org's probed backend capabilities.
type CapabilitiesEntry struct {
	Capabilities domain.Capabilities `json:"capabilities"`
	FetchedAt    time.Time           `json:"fetchedAt"`
}

// ProfileMetadataEntry caches one profile's summary and freshness marker.
type ProfileMetadataEntry struct {
	Profile       domain.QualityProfileSummary `json:"profile"`
	UpdateMarker  string                       `json:"updateMarker"`
	ServerVersion string                       `json:"serverVersion"`
	FetchedAt     time.Time                    `json:"fetchedAt"`
}

// ProfileRulesEntry caches one profile's active rule list, keyed to the
// UpdateMarker that was current when it was fetched.
type ProfileRulesEntry struct {
	Rules        []domain.RuleSummary `json:"rules"`
	UpdateMarker string               `json:"updateMarker"`
	FetchedAt    time.Time            `json:"fetchedAt"`
}

// Capabilities returns the cached entry for org if present and fetched
// within ttl. A miss, expiry, or corrupt file all report found=false with a
// nil error.
func (s *Store) Capabilities(org string, ttl time.Duration) (CapabilitiesEntry, bool, error) {
	var entry CapabilitiesEntry
	ok, err := readJSON(s.capabilitiesPath(org), &entry)
	if err != nil || !ok {
		return CapabilitiesEntry{}, false, err
	}
	if time.Since(entry.FetchedAt) > ttl {
		return CapabilitiesEntry{}, false, nil
	}
	return entry, true, nil
}

// PutCapabilities writes org's capabilities entry atomically.
func (s *Store) PutCapabilities(org string, entry CapabilitiesEntry) error {
	return writeJSON(s.capabilitiesPath(org), entry)
}

// ProfileMetadata returns the cached metadata for org/profileKey, if any.
func (s *Store) ProfileMetadata(org, profileKey string) (ProfileMetadataEntry, bool, error) {
	var entry ProfileMetadataEntry
	ok, err := readJSON(s.profileMetadataPath(org, profileKey), &entry)
	if err != nil || !ok {
		return ProfileMetadataEntry{}, false, err
	}
	return entry, true, nil
}

// PutProfileMetadata writes org/profileKey's metadata entry atomically.
func (s *Store) PutProfileMetadata(org, profileKey string, entry ProfileMetadataEntry) error {
	return writeJSON(s.profileMetadataPath(org, profileKey), entry)
}

// ProfileRules returns the cached rule list for org/profileKey, if any.
// Callers must compare UpdateMarker against a live-fetched marker before
// trusting the result — this method does no freshness checking itself.
func (s *Store) ProfileRules(org, profileKey string) (ProfileRulesEntry, bool, error) {
	var entry ProfileRulesEntry
	ok, err := readJSON(s.profileRulesPath(org, profileKey), &entry)
	if err != nil || !ok {
		return ProfileRulesEntry{}, false, err
	}
	return entry, true, nil
}

// PutProfileRules writes org/profileKey's rule list atomically.
func (s *Store) PutProfileRules(org, profileKey string, entry ProfileRulesEntry) error {
	return writeJSON(s.profileRulesPath(org, profileKey), entry)
}

func (s *Store) capabilitiesPath(org string) string {
	return filepath.Join(s.root, "orgs", sanitize(org), "capabilities.json")
}

func (s *Store) profileMetadataPath(org, profileKey string) string {
	return filepath.Join(s.root, "orgs", sanitize(org), "profiles", sanitize(profileKey), "metadata.json")
}

func (s *Store) profileRulesPath(org, profileKey string) string {
	return filepath.Join(s.root, "orgs", sanitize(org), "profiles", sanitize(profileKey), "rules.json")
}

// sanitize makes org/profile-key values safe as a single path segment —
// Sonar keys can contain ':' and other separators that would otherwise be
// read as directory boundaries or traverse outside the cache root.
func sanitize(value string) string {
	if value == "" {
		return "_"
	}
	return url.PathEscape(value)
}

// readJSON reports ok=false (never an error) for a missing or corrupt file,
// so a cache read never blocks a live fetch.
func readJSON(path string, v any) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, nil
	}
	if err := json.Unmarshal(data, v); err != nil {
		return false, nil
	}
	return true, nil
}

// writeJSON atomically writes v to path: a temp file in the same directory
// is written, flushed, permissioned 0600, then renamed over the target.
func writeJSON(path string, v any) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".son-cache-*.json.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	success = true
	return nil
}
