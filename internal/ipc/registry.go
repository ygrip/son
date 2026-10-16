package ipc

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Entry is one running `son mcp` process's registry record.
type Entry struct {
	PID       int       `json:"pid"`
	Endpoint  string    `json:"endpoint"`
	StartedAt time.Time `json:"startedAt"`
}

// RegistryDir returns (creating if needed) the directory holding one JSON
// file per running `son mcp` process. It deliberately lives under the OS
// temp directory rather than the config directory: a macOS Unix domain
// socket path is limited to roughly 104 bytes, and the config directory
// (e.g. ~/Library/Application Support/son) is often too long once combined
// with a per-PID socket filename.
//
// SON_RUN_DIR overrides the default location. This exists primarily so
// tests can isolate themselves from any real `son mcp` process already
// running on the developer's machine (e.g. the one backing an active
// Claude Code/Codex session) — without it, NotifyAll would reach into that
// shared, machine-global directory and pick up unrelated live entries.
func RegistryDir() (string, error) {
	dir := strings.TrimSpace(os.Getenv("SON_RUN_DIR"))
	if dir == "" {
		dir = filepath.Join(os.TempDir(), fmt.Sprintf("son-%s", currentUID()), "run")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func currentUID() string {
	if u, err := user.Current(); err == nil && u.Uid != "" {
		return u.Uid
	}
	return "unknown"
}

// DefaultEndpoint returns the control-channel endpoint for the current
// process: a Unix socket path on macOS/Linux, or a named pipe name on
// Windows.
func DefaultEndpoint() (string, error) {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`\\.\pipe\son-mcp-%d`, os.Getpid()), nil
	}
	dir, err := RegistryDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, fmt.Sprintf("mcp-%d.sock", os.Getpid())), nil
}

// Register records entry in the registry directory and returns a function
// that removes it again; callers should defer the returned function.
func Register(entry Entry) (remove func(), err error) {
	dir, err := RegistryDir()
	if err != nil {
		return nil, err
	}
	path := registryEntryPath(dir, entry.PID)
	data, err := json.Marshal(entry)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(path) }, nil
}

// List returns every registered Entry. Files that fail to parse are
// skipped rather than failing the whole listing.
func List() ([]Entry, error) {
	dir, err := RegistryDir()
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(files))
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			continue
		}
		var entry Entry
		if err := json.Unmarshal(data, &entry); err != nil {
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// NotifyAll sends cmd to every registered process, self-healing by removing
// the registry entry of any process that no longer answers (e.g. it was
// killed rather than shut down cleanly).
func NotifyAll(cmd Command) (notified int, err error) {
	entries, err := List()
	if err != nil {
		return 0, err
	}
	dir, dirErr := RegistryDir()
	for _, entry := range entries {
		if _, sendErr := Send(entry.Endpoint, cmd); sendErr != nil {
			if dirErr == nil {
				_ = os.Remove(registryEntryPath(dir, entry.PID))
			}
			continue
		}
		notified++
	}
	return notified, nil
}

func registryEntryPath(dir string, pid int) string {
	return filepath.Join(dir, fmt.Sprintf("%d.json", pid))
}
