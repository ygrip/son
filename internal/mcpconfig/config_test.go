package mcpconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallConfiguresDetectedClientsWithoutOverwrite(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	claude := filepath.Join(home, ".claude.json")
	if err := os.MkdirAll(codex, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codex, "config.toml"), []byte("model = \"test\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claude, []byte(`{"mcpServers":{"other":{"command":"other"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	results, err := Install("/tmp/son", home, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || !results[0].Changed || !results[1].Changed {
		t.Fatalf("results=%#v", results)
	}
	codexContent, _ := os.ReadFile(filepath.Join(codex, "config.toml"))
	claudeContent, _ := os.ReadFile(claude)
	if !strings.Contains(string(codexContent), "[mcp_servers.son]") || !strings.Contains(string(claudeContent), `"son"`) {
		t.Fatal("Son configuration missing")
	}
	again, err := Install("/tmp/son", home, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if again[0].Changed || again[1].Changed {
		t.Fatalf("existing entries were overwritten: %#v", again)
	}
}

func TestInstallUsesSiblingLauncherForSonBin(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codex, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(codex, "config.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	binary := filepath.Join(binDir, "son-bin")
	launcher := filepath.Join(binDir, "son")
	for _, path := range []string{binary, launcher} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := Install(binary, home, "codex"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(codex, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `command = "`+launcher+`"`) {
		t.Fatalf("Codex MCP config = %q, want launcher %q", content, launcher)
	}
}

func TestInstallRepairsLegacyCodexSonBinEntry(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codex, 0o700); err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	binary := filepath.Join(binDir, "son-bin")
	launcher := filepath.Join(binDir, "son")
	for _, path := range []string{binary, launcher} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	legacy := "[mcp_servers.son]\ncommand = \"" + binary + "\"\nargs = [\"mcp\"]\n"
	if err := os.WriteFile(filepath.Join(codex, "config.toml"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	results, err := Install(binary, home, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || !results[0].Changed || results[0].Message != "repaired" {
		t.Fatalf("results = %#v, want repaired Codex entry", results)
	}
	content, err := os.ReadFile(filepath.Join(codex, "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `command = "`+launcher+`"`) {
		t.Fatalf("Codex MCP config = %q, want launcher %q", content, launcher)
	}
}
