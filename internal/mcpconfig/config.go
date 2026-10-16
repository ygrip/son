package mcpconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ygrip/son/internal/errs"
)

type Result struct {
	Client  string
	Path    string
	Changed bool
	Message string
}

func Install(binary, home, client string) ([]Result, error) {
	if client == "" {
		client = "auto"
	}
	launcherBinary := launcher(binary)
	var results []Result
	if client == "auto" || client == "codex" {
		result, err := configureCodex(filepath.Join(home, ".codex", "config.toml"), launcherBinary, binary)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	if client == "auto" || client == "claude" {
		result, err := configureClaude(filepath.Join(home, ".claude.json"), launcherBinary)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	if client != "auto" && client != "codex" && client != "claude" {
		return nil, errs.New(errs.Config, "unknown MCP client "+client, "Use --client auto, codex, or claude.", nil)
	}
	return results, nil
}

// launcher preserves the environment-loading shell wrapper installed beside
// son-bin. MCP clients are usually launched outside an interactive shell, so
// registering son-bin directly bypasses that wrapper and loses SONAR_* vars.
func launcher(binary string) string {
	if filepath.Base(binary) != "son-bin" {
		return binary
	}
	candidate := filepath.Join(filepath.Dir(binary), "son")
	info, err := os.Stat(candidate)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return binary
	}
	return candidate
}

func configureCodex(path, binary, legacyBinary string) (Result, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Result{Client: "codex", Path: path, Message: "not detected"}, nil
	} else if err != nil {
		return Result{}, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	if strings.Contains(string(content), "[mcp_servers.son]") {
		if updated, ok := replaceCodexSonCommand(content, legacyBinary, binary); binary != legacyBinary && ok {
			if err := backup(path); err != nil {
				return Result{}, err
			}
			if err := os.WriteFile(path, updated, 0o600); err != nil {
				return Result{}, err
			}
			return Result{Client: "codex", Path: path, Changed: true, Message: "repaired"}, nil
		}
		return Result{Client: "codex", Path: path, Message: "already configured"}, nil
	}
	if err := backup(path); err != nil {
		return Result{}, err
	}
	entry := fmt.Sprintf("\n[mcp_servers.son]\ncommand = %q\nargs = [\"mcp\"]\n", binary)
	if err := os.WriteFile(path, append(content, []byte(entry)...), 0o600); err != nil {
		return Result{}, err
	}
	return Result{Client: "codex", Path: path, Changed: true, Message: "configured"}, nil
}

func replaceCodexSonCommand(content []byte, command, replacement string) ([]byte, bool) {
	inSon := false
	want := fmt.Sprintf("command = %q", command)
	replaceWith := fmt.Sprintf("command = %q", replacement)
	lines := strings.SplitAfter(string(content), "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inSon = trimmed == "[mcp_servers.son]"
			continue
		}
		if inSon && trimmed == want {
			lines[i] = strings.Replace(line, want, replaceWith, 1)
			return []byte(strings.Join(lines, "")), true
		}
	}
	return nil, false
}

func configureClaude(path, binary string) (Result, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return Result{Client: "claude", Path: path, Message: "not detected"}, nil
	} else if err != nil {
		return Result{}, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	var root map[string]any
	if err := json.Unmarshal(content, &root); err != nil {
		return Result{}, errs.Wrap(errs.Config, "cannot parse Claude settings", "Repair "+path+" before configuring Son MCP.", err)
	}
	servers, _ := root["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
		root["mcpServers"] = servers
	}
	if _, exists := servers["son"]; exists {
		return Result{Client: "claude", Path: path, Message: "already configured"}, nil
	}
	if err := backup(path); err != nil {
		return Result{}, err
	}
	servers["son"] = map[string]any{"command": binary, "args": []string{"mcp"}}
	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return Result{}, err
	}
	encoded = append(encoded, '\n')
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return Result{}, err
	}
	return Result{Client: "claude", Path: path, Changed: true, Message: "configured"}, nil
}

func backup(path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path+".son-backup-"+time.Now().UTC().Format("20060102150405"), content, 0o600)
}
