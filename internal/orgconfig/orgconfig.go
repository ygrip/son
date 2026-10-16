// Package orgconfig reads and writes Son's global multi-org configuration
// file (config.toml). It owns the file exclusively: writes are always a full
// atomic rewrite (read -> mutate in memory -> validate -> write temp file ->
// rename), never a partial edit over the live file.
package orgconfig

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

// TokenEntry is the TOML representation of domain.TokenRef.
type TokenEntry struct {
	Type  string `toml:"type"`
	Value string `toml:"value"`
}

// OrgEntry is the TOML representation of one [orgs.<name>] table.
type OrgEntry struct {
	Provider     string     `toml:"provider"`
	URL          string     `toml:"url"`
	Organization string     `toml:"organization,omitempty"`
	Token        TokenEntry `toml:"token"`
}

// File is the full contents of config.toml.
type File struct {
	Version    int                 `toml:"version"`
	DefaultOrg string              `toml:"default_org,omitempty"`
	Orgs       map[string]OrgEntry `toml:"orgs"`
}

const currentVersion = 1

// Path resolves the config file path: SON_CONFIG environment variable
// overrides an OS-native default location.
func Path() (string, error) {
	if override := os.Getenv("SON_CONFIG"); override != "" {
		return override, nil
	}
	dir, err := defaultDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.toml"), nil
}

func defaultDir() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "son"), nil
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "son"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "AppData", "Roaming", "son"), nil
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "son"), nil
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".config", "son"), nil
	}
}

// Load reads the config file at Path(). A missing file is not an error: it
// returns an empty, valid File so a fresh install has a well-defined zero
// state.
func Load() (File, error) {
	path, err := Path()
	if err != nil {
		return File{}, err
	}
	return LoadFrom(path)
}

// LoadFrom reads and validates the config file at path.
func LoadFrom(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return File{Version: currentVersion, Orgs: map[string]OrgEntry{}}, nil
		}
		return File{}, errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("read config: %s", err), "Check the file at `son config path` is readable.", err)
	}
	var file File
	if err := toml.Unmarshal(data, &file); err != nil {
		return File{}, errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("parse config: %s", err), "Fix the TOML syntax, or run `son config validate` for details.", err)
	}
	if file.Orgs == nil {
		file.Orgs = map[string]OrgEntry{}
	}
	if err := Validate(file); err != nil {
		return File{}, err
	}
	return file, nil
}

// Save writes file to Path() atomically.
func Save(file File) error {
	path, err := Path()
	if err != nil {
		return err
	}
	return SaveTo(path, file)
}

// SaveTo validates file, then atomically rewrites path: a temp file is
// written in the same directory, flushed, permissioned 0600, then renamed
// over the target. The live file is never partially written.
func SaveTo(path string, file File) error {
	if err := Validate(file); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("create config directory: %s", err), "", err)
	}
	data, err := toml.Marshal(file)
	if err != nil {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("encode config: %s", err), "", err)
	}
	tmp, err := os.CreateTemp(dir, ".son-config-*.toml.tmp")
	if err != nil {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("create temp config file: %s", err), "", err)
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
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("write temp config file: %s", err), "", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("flush temp config file: %s", err), "", err)
	}
	if err := tmp.Close(); err != nil {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("close temp config file: %s", err), "", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("set config file permissions: %s", err), "", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("replace config file: %s", err), "", err)
	}
	success = true
	return nil
}

// Validate checks structural and cross-field invariants of file.
func Validate(file File) error {
	if file.Version != 0 && file.Version != currentVersion {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("unsupported config version %d", file.Version), "Upgrade son, or fix the `version` field in config.toml.", nil)
	}
	for name, entry := range file.Orgs {
		if name == "" {
			return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, "organization name must not be empty", "", nil)
		}
		if err := validateOrgEntry(name, entry); err != nil {
			return err
		}
	}
	if file.DefaultOrg != "" {
		if _, ok := file.Orgs[file.DefaultOrg]; !ok {
			return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("default_org %q does not reference a configured organization", file.DefaultOrg), "Run `son org default <name>` with an existing organization, or `son org setup <name>` first.", nil)
		}
	}
	return nil
}

func validateOrgEntry(name string, entry OrgEntry) error {
	switch domain.Provider(entry.Provider) {
	case domain.ProviderServer, domain.ProviderCloud:
	default:
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q: provider must be \"server\" or \"cloud\", got %q", name, entry.Provider), "", nil)
	}
	if domain.Provider(entry.Provider) == domain.ProviderCloud && entry.Organization == "" {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q: cloud provider requires \"organization\"", name), "", nil)
	}
	if entry.URL == "" {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q: url is required", name), "", nil)
	}
	parsed, err := url.Parse(entry.URL)
	if err != nil || !parsed.IsAbs() || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q: url must be an absolute http(s) URL", name), "", nil)
	}
	switch domain.TokenType(entry.Token.Type) {
	case domain.TokenEnv, domain.TokenKeychain, domain.TokenPlain:
	default:
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q: token.type must be \"env\", \"keychain\", or \"plain\", got %q", name, entry.Token.Type), "", nil)
	}
	if entry.Token.Value == "" {
		return errs.NewCoded(errs.Config, errs.CodeInvalidOrgConfig, fmt.Sprintf("organization %q: token.value is required", name), "", nil)
	}
	return nil
}

// Org returns the resolved OrgContext for name, if configured.
func (f File) Org(name string) (domain.OrgContext, bool) {
	entry, ok := f.Orgs[name]
	if !ok {
		return domain.OrgContext{}, false
	}
	return domain.OrgContext{
		Name:         name,
		Provider:     domain.Provider(entry.Provider),
		URL:          entry.URL,
		Organization: entry.Organization,
		Token: domain.TokenRef{
			Type:  domain.TokenType(entry.Token.Type),
			Value: entry.Token.Value,
		},
	}, true
}

// OrgNames returns the configured organization names, sorted.
func (f File) OrgNames() []string {
	names := make([]string, 0, len(f.Orgs))
	for name := range f.Orgs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
