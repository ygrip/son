package sonarcache

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ygrip/son/internal/domain"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return store
}

func TestCapabilitiesRoundTrip(t *testing.T) {
	store := openTestStore(t)
	want := CapabilitiesEntry{Capabilities: domain.Capabilities{Provider: domain.ProviderServer, SecurityHotspots: true}, FetchedAt: time.Now()}
	if err := store.PutCapabilities("work", want); err != nil {
		t.Fatalf("PutCapabilities: %v", err)
	}
	got, ok, err := store.Capabilities("work", time.Hour)
	if err != nil || !ok {
		t.Fatalf("Capabilities: ok=%v err=%v", ok, err)
	}
	if got.Capabilities.Provider != domain.ProviderServer || !got.Capabilities.SecurityHotspots {
		t.Fatalf("got = %#v", got)
	}
}

func TestCapabilitiesMissReturnsFalseNoError(t *testing.T) {
	store := openTestStore(t)
	_, ok, err := store.Capabilities("ghost-org", time.Hour)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v, want a clean miss", ok, err)
	}
}

func TestCapabilitiesExpiresPastTTL(t *testing.T) {
	store := openTestStore(t)
	stale := CapabilitiesEntry{Capabilities: domain.Capabilities{Provider: domain.ProviderServer}, FetchedAt: time.Now().Add(-2 * time.Hour)}
	if err := store.PutCapabilities("work", stale); err != nil {
		t.Fatalf("PutCapabilities: %v", err)
	}
	_, ok, err := store.Capabilities("work", time.Hour)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v, want expired entry treated as a miss", ok, err)
	}
}

func TestCorruptCapabilitiesFileFallsBackToMiss(t *testing.T) {
	store := openTestStore(t)
	path := store.capabilitiesPath("work")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, ok, err := store.Capabilities("work", time.Hour)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v, want corrupt file treated as a clean miss", ok, err)
	}
}

func TestProfileMetadataRoundTrip(t *testing.T) {
	store := openTestStore(t)
	want := ProfileMetadataEntry{
		Profile:       domain.QualityProfileSummary{Key: "p1", Name: "Sonar way", Language: "go", Rules: 5},
		UpdateMarker:  "2026-01-01T00:00:00+0000",
		ServerVersion: "10.5",
		FetchedAt:     time.Now(),
	}
	if err := store.PutProfileMetadata("work", "p1", want); err != nil {
		t.Fatalf("PutProfileMetadata: %v", err)
	}
	got, ok, err := store.ProfileMetadata("work", "p1")
	if err != nil || !ok {
		t.Fatalf("ProfileMetadata: ok=%v err=%v", ok, err)
	}
	if got.UpdateMarker != want.UpdateMarker || got.Profile.Key != "p1" {
		t.Fatalf("got = %#v", got)
	}
}

func TestProfileRulesRoundTrip(t *testing.T) {
	store := openTestStore(t)
	want := ProfileRulesEntry{
		Rules:        []domain.RuleSummary{{Key: "go:S1", Active: true, Severity: "MAJOR"}},
		UpdateMarker: "marker-1",
		FetchedAt:    time.Now(),
	}
	if err := store.PutProfileRules("work", "p1", want); err != nil {
		t.Fatalf("PutProfileRules: %v", err)
	}
	got, ok, err := store.ProfileRules("work", "p1")
	if err != nil || !ok {
		t.Fatalf("ProfileRules: ok=%v err=%v", ok, err)
	}
	if len(got.Rules) != 1 || got.Rules[0].Key != "go:S1" || got.UpdateMarker != "marker-1" {
		t.Fatalf("got = %#v", got)
	}
}

func TestProfileRulesMissingIsCleanMiss(t *testing.T) {
	store := openTestStore(t)
	_, ok, err := store.ProfileRules("work", "ghost-profile")
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v, want a clean miss", ok, err)
	}
}

func TestPutLeavesNoTempFilesBehind(t *testing.T) {
	store := openTestStore(t)
	if err := store.PutCapabilities("work", CapabilitiesEntry{FetchedAt: time.Now()}); err != nil {
		t.Fatalf("PutCapabilities: %v", err)
	}
	dir := filepath.Dir(store.capabilitiesPath("work"))
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "capabilities.json" {
		t.Fatalf("dir entries = %v, want only capabilities.json (no leftover temp file)", entries)
	}
}

func TestSanitizeKeysWithColonsDoNotEscapeTheStore(t *testing.T) {
	store := openTestStore(t)
	entry := ProfileMetadataEntry{Profile: domain.QualityProfileSummary{Key: "org:profile"}, FetchedAt: time.Now()}
	if err := store.PutProfileMetadata("work", "org:profile-key", entry); err != nil {
		t.Fatalf("PutProfileMetadata: %v", err)
	}
	got, ok, err := store.ProfileMetadata("work", "org:profile-key")
	if err != nil || !ok || got.Profile.Key != "org:profile" {
		t.Fatalf("got=%#v ok=%v err=%v", got, ok, err)
	}
	path := store.profileMetadataPath("work", "org:profile-key")
	if filepath.Dir(filepath.Dir(path)) != filepath.Join(store.root, "orgs", "work", "profiles") {
		t.Fatalf("path escaped the expected profiles directory: %s", path)
	}
}
