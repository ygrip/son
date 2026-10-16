package orgconfig

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ygrip/son/internal/domain"
)

func TestPathHonorsSONConfigOverride(t *testing.T) {
	override := filepath.Join(t.TempDir(), "custom.toml")
	t.Setenv("SON_CONFIG", override)
	path, err := Path()
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	if path != override {
		t.Fatalf("Path = %q, want %q", path, override)
	}
}

func TestPathFallsBackToOSDefault(t *testing.T) {
	t.Setenv("SON_CONFIG", "")
	path, err := Path()
	if err != nil {
		t.Fatalf("Path: %v", err)
	}
	if !filepath.IsAbs(path) {
		t.Fatalf("Path = %q, want absolute", path)
	}
	if filepath.Base(path) != "config.toml" {
		t.Fatalf("Path = %q, want basename config.toml", path)
	}
}

func TestLoadFromMissingFileReturnsEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does-not-exist.toml")
	file, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if file.Version != currentVersion {
		t.Fatalf("Version = %d, want %d", file.Version, currentVersion)
	}
	if file.Orgs == nil || len(file.Orgs) != 0 {
		t.Fatalf("Orgs = %#v, want empty non-nil map", file.Orgs)
	}
}

func validFile() File {
	return File{
		Version:    currentVersion,
		DefaultOrg: "work",
		Orgs: map[string]OrgEntry{
			"work": {
				Provider: "server",
				URL:      "https://sonar.company.com",
				Token:    TokenEntry{Type: "env", Value: "SONAR_WORK_TOKEN"},
			},
			"personal": {
				Provider:     "cloud",
				URL:          "https://sonarcloud.io",
				Organization: "ygrip",
				Token:        TokenEntry{Type: "keychain", Value: "son/personal"},
			},
		},
	}
}

func TestSaveToThenLoadFromRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	want := validFile()
	if err := SaveTo(path, want); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got.DefaultOrg != want.DefaultOrg || len(got.Orgs) != len(want.Orgs) {
		t.Fatalf("LoadFrom = %#v, want %#v", got, want)
	}
	org, ok := got.Org("personal")
	if !ok {
		t.Fatalf("Org(personal) not found")
	}
	if org.Organization != "ygrip" || org.Token.Type != domain.TokenKeychain || org.Token.Value != "son/personal" {
		t.Fatalf("Org(personal) = %#v", org)
	}
}

func TestSaveToIsAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := SaveTo(path, validFile()); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("directory has %d entries after save, want exactly config.toml (no leftover temp file): %v", len(entries), entries)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions = %v, want 0600", info.Mode().Perm())
	}
}

func TestSaveToNeverWritesOverInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := SaveTo(path, validFile()); err != nil {
		t.Fatalf("SaveTo(valid): %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	invalid := validFile()
	invalid.Orgs["broken"] = OrgEntry{Provider: "bogus", URL: "https://x", Token: TokenEntry{Type: "env", Value: "X"}}
	if err := SaveTo(path, invalid); err == nil {
		t.Fatalf("SaveTo(invalid) succeeded, want error")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("SaveTo(invalid) mutated the file on disk")
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	cases := map[string]func(File) File{
		"unsupported version": func(f File) File { f.Version = 99; return f },
		"bad provider": func(f File) File {
			f.Orgs["work"] = OrgEntry{Provider: "enterprise", URL: "https://x", Token: TokenEntry{Type: "env", Value: "X"}}
			return f
		},
		"cloud missing organization": func(f File) File {
			f.Orgs["work"] = OrgEntry{Provider: "cloud", URL: "https://sonarcloud.io", Token: TokenEntry{Type: "env", Value: "X"}}
			return f
		},
		"missing url": func(f File) File {
			f.Orgs["work"] = OrgEntry{Provider: "server", Token: TokenEntry{Type: "env", Value: "X"}}
			return f
		},
		"relative url": func(f File) File {
			f.Orgs["work"] = OrgEntry{Provider: "server", URL: "sonar.company.com", Token: TokenEntry{Type: "env", Value: "X"}}
			return f
		},
		"bad token type": func(f File) File {
			f.Orgs["work"] = OrgEntry{Provider: "server", URL: "https://x", Token: TokenEntry{Type: "sms", Value: "X"}}
			return f
		},
		"empty token value": func(f File) File {
			f.Orgs["work"] = OrgEntry{Provider: "server", URL: "https://x", Token: TokenEntry{Type: "env", Value: ""}}
			return f
		},
		"default_org not configured": func(f File) File { f.DefaultOrg = "ghost"; return f },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			file := File{Version: currentVersion, Orgs: map[string]OrgEntry{}}
			file = mutate(file)
			if err := Validate(file); err == nil {
				t.Fatalf("Validate(%s) succeeded, want error", name)
			}
		})
	}
}

func TestOrgNamesSorted(t *testing.T) {
	file := validFile()
	names := file.OrgNames()
	if len(names) != 2 || names[0] != "personal" || names[1] != "work" {
		t.Fatalf("OrgNames = %v, want [personal work]", names)
	}
}
