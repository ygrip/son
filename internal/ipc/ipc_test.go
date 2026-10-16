package ipc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ygrip/son/internal/configstore"
	"github.com/ygrip/son/internal/orgconfig"
)

func testStore(t *testing.T, defaultOrg string) *configstore.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	file := orgconfig.File{
		Version:    1,
		DefaultOrg: defaultOrg,
		Orgs: map[string]orgconfig.OrgEntry{
			defaultOrg: {Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "env", Value: "X"}},
		},
	}
	data, err := toml.Marshal(file)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	store, err := configstore.New(path)
	if err != nil {
		t.Fatalf("configstore.New: %v", err)
	}
	return store
}

// shortTempDir returns a fresh temp directory directly under the OS temp
// root (not nested under t.TempDir()'s per-subtest path, which — once it
// includes a long test name — regularly exceeds the ~104-byte sockaddr_un
// limit on macOS/BSD and makes net.Listen("unix", ...) fail with "bind:
// invalid argument").
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "son-ipc-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func testEndpoint(t *testing.T) string {
	t.Helper()
	return filepath.Join(shortTempDir(t), "s.sock")
}

func startServer(t *testing.T, store *configstore.Store) (endpoint string, shutdownCalled func() bool) {
	t.Helper()
	endpoint = testEndpoint(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	called := make(chan struct{}, 1)
	server, err := Serve(ctx, store, endpoint, func() { called <- struct{}{} })
	if err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return endpoint, func() bool {
		select {
		case <-called:
			return true
		case <-time.After(500 * time.Millisecond):
			return false
		}
	}
}

func TestPingRoundTrip(t *testing.T) {
	store := testStore(t, "work")
	endpoint, _ := startServer(t, store)
	response, err := Send(endpoint, Ping)
	if err != nil {
		t.Fatalf("Send(PING): %v", err)
	}
	if response != "PONG" {
		t.Fatalf("response = %q, want PONG", response)
	}
}

func TestStatusReturnsGenerationAndDefaultOrg(t *testing.T) {
	store := testStore(t, "work")
	endpoint, _ := startServer(t, store)
	response, err := Send(endpoint, Status)
	if err != nil {
		t.Fatalf("Send(STATUS): %v", err)
	}
	var status StatusResponse
	if err := json.Unmarshal([]byte(response), &status); err != nil {
		t.Fatalf("unmarshal STATUS payload %q: %v", response, err)
	}
	if status.Generation != 1 || status.DefaultOrg != "work" || status.Orgs != 1 {
		t.Fatalf("status = %#v", status)
	}
}

func TestReloadConfigTriggersStoreReload(t *testing.T) {
	store := testStore(t, "work")
	endpoint, _ := startServer(t, store)

	// Rewrite the config file the store was created from with a new
	// default org, then ask the server to reload.
	data, err := toml.Marshal(orgconfig.File{
		Version:    1,
		DefaultOrg: "personal",
		Orgs: map[string]orgconfig.OrgEntry{
			"personal": {Provider: "cloud", URL: "https://sonarcloud.io", Organization: "ygrip", Token: orgconfig.TokenEntry{Type: "env", Value: "Y"}},
		},
	})
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if err := os.WriteFile(store.Path(), data, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if _, err := Send(endpoint, ReloadConfig); err != nil {
		t.Fatalf("Send(RELOAD_CONFIG): %v", err)
	}
	snapshot := store.Current()
	if snapshot.Generation != 2 || snapshot.File.DefaultOrg != "personal" {
		t.Fatalf("snapshot = %#v, want generation 2 / personal", snapshot)
	}
}

func TestReloadConfigReturnsErrorOnInvalidConfig(t *testing.T) {
	store := testStore(t, "work")
	endpoint, _ := startServer(t, store)

	if err := os.WriteFile(store.Path(), []byte("not valid toml [[["), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := Send(endpoint, ReloadConfig); err == nil {
		t.Fatalf("Send(RELOAD_CONFIG) succeeded on invalid config, want error")
	}
	if store.Current().Generation != 1 {
		t.Fatalf("Generation = %d, want unchanged 1", store.Current().Generation)
	}
}

func TestShutdownInvokesCallback(t *testing.T) {
	store := testStore(t, "work")
	endpoint, called := startServer(t, store)
	if _, err := Send(endpoint, Shutdown); err != nil {
		t.Fatalf("Send(SHUTDOWN): %v", err)
	}
	if !called() {
		t.Fatalf("onShutdown callback was not invoked")
	}
}

func TestSendToDeadEndpointFails(t *testing.T) {
	endpoint := testEndpoint(t) // never served
	if _, err := Send(endpoint, Ping); err == nil {
		t.Fatalf("Send to a non-existent endpoint succeeded, want error")
	}
}
