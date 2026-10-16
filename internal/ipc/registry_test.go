package ipc

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ygrip/son/internal/configstore"
)

// testFakePID picks a PID far outside any real process range, so these
// tests never collide with genuine son-mcp registry entries a developer
// might have running on the machine while `go test` executes.
func testFakePID(offset int) int { return 900_000 + offset }

func registerFake(t *testing.T, offset int, endpoint string) {
	t.Helper()
	remove, err := Register(Entry{PID: testFakePID(offset), Endpoint: endpoint, StartedAt: time.Now()})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	t.Cleanup(remove)
}

func filterFake(entries []Entry) []Entry {
	filtered := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.PID >= 900_000 && entry.PID < 1_000_000 {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func TestConcurrentRegisterAndList(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			registerFake(t, i, filepath.Join(t.TempDir(), "fake.sock"))
		}(i)
	}
	wg.Wait()

	entries, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := len(filterFake(entries)); got != 10 {
		t.Fatalf("filterFake(List()) = %d entries, want 10", got)
	}
}

func fakeServer(t *testing.T, store *configstore.Store) string {
	t.Helper()
	endpoint := filepath.Join(shortTempDir(t), "s.sock")
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	server, err := Serve(ctx, store, endpoint, nil)
	if err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return endpoint
}

func fakeStore(t *testing.T) *configstore.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	store, err := configstore.New(path)
	if err != nil {
		t.Fatalf("configstore.New: %v", err)
	}
	return store
}

func TestNotifyAllReachesEveryRegisteredProcess(t *testing.T) {
	store := fakeStore(t)
	for i := 0; i < 3; i++ {
		registerFake(t, 100+i, fakeServer(t, store))
	}
	notified, err := NotifyAll(Ping)
	if err != nil {
		t.Fatalf("NotifyAll: %v", err)
	}
	if notified < 3 {
		t.Fatalf("notified = %d, want at least 3", notified)
	}
}

func TestNotifyAllRemovesStaleEntries(t *testing.T) {
	registerFake(t, 200, filepath.Join(t.TempDir(), "dead.sock")) // nothing listens here

	if _, err := NotifyAll(Ping); err != nil {
		t.Fatalf("NotifyAll: %v", err)
	}

	entries, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, entry := range entries {
		if entry.PID == testFakePID(200) {
			t.Fatalf("stale entry for dead PID %d was not cleaned up", entry.PID)
		}
	}
}
