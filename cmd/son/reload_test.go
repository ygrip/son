package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ygrip/son/internal/configstore"
	"github.com/ygrip/son/internal/ipc"
	"github.com/ygrip/son/internal/orgconfig"
)

// TestConfigMutationNotifiesRunningProcess drives `son org default` and
// `son config reload` end to end against a real in-process ipc.Serve bound
// to a configstore.Store, exercising the full save -> notify -> reload path.
func TestConfigMutationNotifiesRunningProcess(t *testing.T) {
	withTempConfig(t)
	server := authServer(t, true, 200)

	// Seed two orgs so `org default` has something to switch between.
	var out, errOut bytes.Buffer
	if code := orgSetup(context.Background(), []string{"work", "--non-interactive", "--type", "server", "--url", server.URL, "--token", "secret"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgSetup(work): %s", errOut.String())
	}
	out.Reset()
	if code := orgSetup(context.Background(), []string{"personal", "--non-interactive", "--type", "server", "--url", server.URL, "--token", "secret2"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgSetup(personal): %s", errOut.String())
	}

	// Start a real config store + IPC server, as `son mcp` would.
	configPath, err := orgconfig.Path()
	if err != nil {
		t.Fatalf("orgconfig.Path: %v", err)
	}
	store, err := configstore.New(configPath)
	if err != nil {
		t.Fatalf("configstore.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	// A short path directly under the OS temp root, not nested under
	// t.TempDir()'s long per-subtest path, which can exceed the
	// sockaddr_un length limit on macOS/BSD.
	shortDir, err := os.MkdirTemp("", "son-ipc-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortDir) })
	endpoint := filepath.Join(shortDir, "s.sock")
	ipcServer, err := ipc.Serve(ctx, store, endpoint, nil)
	if err != nil {
		t.Fatalf("ipc.Serve: %v", err)
	}
	t.Cleanup(func() { _ = ipcServer.Close() })
	remove, err := ipc.Register(ipc.Entry{PID: 900777, Endpoint: endpoint, StartedAt: time.Now()})
	if err != nil {
		t.Fatalf("ipc.Register: %v", err)
	}
	t.Cleanup(remove)

	if store.Current().Generation != 1 {
		t.Fatalf("initial Generation = %d, want 1", store.Current().Generation)
	}

	out.Reset()
	if code := orgDefault([]string{"personal"}, &out, &errOut); code != 0 {
		t.Fatalf("orgDefault: %s", errOut.String())
	}
	if !strings.Contains(out.String(), "Running Son process reloaded configuration") {
		t.Fatalf("output = %q, want the reload confirmation line", out.String())
	}
	if store.Current().Generation != 2 || store.Current().File.DefaultOrg != "personal" {
		t.Fatalf("store snapshot = %#v, want generation 2 / personal", store.Current())
	}

	// `son config reload` also reaches the running process directly.
	out.Reset()
	if code := configReload(nil, &out, &errOut); code != 0 {
		t.Fatalf("configReload: %s", errOut.String())
	}
	if store.Current().Generation != 3 {
		t.Fatalf("Generation after config reload = %d, want 3", store.Current().Generation)
	}
}

// TestConfigMutationWithNoRunningProcessStillSucceeds covers the "no
// process running" branch of §12: saving must succeed and print only the
// single confirmation line, never hang waiting for a process that isn't
// there.
func TestConfigMutationWithNoRunningProcessStillSucceeds(t *testing.T) {
	withTempConfig(t)
	server := authServer(t, true, 200)

	var out, errOut bytes.Buffer
	if code := orgSetup(context.Background(), []string{"work", "--non-interactive", "--type", "server", "--url", server.URL, "--token", "secret", "--default"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgAdd: %s", errOut.String())
	}
	if strings.Contains(out.String(), "Running Son process reloaded configuration") {
		t.Fatalf("output = %q, want no reload line when nothing is listening", out.String())
	}
	if !strings.Contains(out.String(), "Configuration saved") {
		t.Fatalf("output = %q, want the saved confirmation line", out.String())
	}
}
