package configstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ygrip/son/internal/orgconfig"
)

func writeConfig(t *testing.T, path string, file orgconfig.File) {
	t.Helper()
	data, err := toml.Marshal(file)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func validFile(defaultOrg string) orgconfig.File {
	return orgconfig.File{
		Version:    1,
		DefaultOrg: defaultOrg,
		Orgs: map[string]orgconfig.OrgEntry{
			defaultOrg: {Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "env", Value: "X"}},
		},
	}
}

func TestNewSeedsGenerationOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeConfig(t, path, validFile("work"))
	store, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if store.Current().Generation != 1 {
		t.Fatalf("Generation = %d, want 1", store.Current().Generation)
	}
}

func TestReloadIncrementsGenerationOnSuccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeConfig(t, path, validFile("work"))
	store, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	writeConfig(t, path, validFile("personal"))
	if err := store.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	snapshot := store.Current()
	if snapshot.Generation != 2 {
		t.Fatalf("Generation = %d, want 2", snapshot.Generation)
	}
	if snapshot.File.DefaultOrg != "personal" {
		t.Fatalf("DefaultOrg = %q, want personal", snapshot.File.DefaultOrg)
	}
}

func TestReloadFailurePreservesOldSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeConfig(t, path, validFile("work"))
	store, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := os.WriteFile(path, []byte("not valid toml [[["), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := store.Reload(context.Background()); err == nil {
		t.Fatalf("Reload succeeded on invalid config, want error")
	}
	snapshot := store.Current()
	if snapshot.Generation != 1 || snapshot.File.DefaultOrg != "work" {
		t.Fatalf("snapshot = %#v, want unchanged generation 1 / work", snapshot)
	}
}

func TestCapturedSnapshotUnaffectedByLaterReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeConfig(t, path, validFile("work"))
	store, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	captured := store.Current()

	writeConfig(t, path, validFile("personal"))
	if err := store.Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}

	if captured.Generation != 1 || captured.File.DefaultOrg != "work" {
		t.Fatalf("captured snapshot mutated: %#v", captured)
	}
	if store.Current().Generation != 2 {
		t.Fatalf("Current().Generation = %d, want 2", store.Current().Generation)
	}
}

func TestRapidReloadsProduceStrictlyIncreasingGenerations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	writeConfig(t, path, validFile("work"))
	store, err := New(path)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var last uint64 = 1
	for i := 0; i < 20; i++ {
		if err := store.Reload(context.Background()); err != nil {
			t.Fatalf("Reload[%d]: %v", i, err)
		}
		generation := store.Current().Generation
		if generation != last+1 {
			t.Fatalf("Reload[%d].Generation = %d, want %d", i, generation, last+1)
		}
		last = generation
	}
}
