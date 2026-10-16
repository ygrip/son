package orgresolve

import (
	"testing"

	"github.com/ygrip/son/internal/errs"
	"github.com/ygrip/son/internal/orgconfig"
)

func testFile() orgconfig.File {
	return orgconfig.File{
		Version:    1,
		DefaultOrg: "work",
		Orgs: map[string]orgconfig.OrgEntry{
			"work":     {Provider: "server", URL: "https://sonar.company.com", Token: orgconfig.TokenEntry{Type: "env", Value: "SONAR_WORK_TOKEN"}},
			"personal": {Provider: "cloud", URL: "https://sonarcloud.io", Organization: "ygrip", Token: orgconfig.TokenEntry{Type: "env", Value: "SONAR_PERSONAL_TOKEN"}},
		},
	}
}

func TestResolvePrecedence(t *testing.T) {
	file := testFile()

	// explicit --org wins over everything.
	resolution, err := Resolve(file, "personal", "work")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolution.Org.Name != "personal" || resolution.Source != "flag" {
		t.Fatalf("Resolve = %#v", resolution)
	}

	// project binding wins over the default when no explicit org given.
	resolution, err = Resolve(file, "", "personal")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolution.Org.Name != "personal" || resolution.Source != "project" {
		t.Fatalf("Resolve = %#v", resolution)
	}

	// default org used only when neither explicit nor bound org is set.
	resolution, err = Resolve(file, "", "")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolution.Org.Name != "work" || resolution.Source != "default" {
		t.Fatalf("Resolve = %#v", resolution)
	}
}

func TestResolveExplicitOrgNotFound(t *testing.T) {
	_, err := Resolve(testFile(), "ghost", "")
	if errs.CodeOf(err) != errs.CodeOrgNotFound {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeOrgNotFound)
	}
}

func TestResolveProjectBoundOrgNotFound(t *testing.T) {
	_, err := Resolve(testFile(), "", "ghost")
	if errs.CodeOf(err) != errs.CodeOrgNotFound {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeOrgNotFound)
	}
}

func TestResolveNoDefaultOrg(t *testing.T) {
	file := testFile()
	file.DefaultOrg = ""
	_, err := Resolve(file, "", "")
	if errs.CodeOf(err) != errs.CodeNoDefaultOrg {
		t.Fatalf("CodeOf = %q, want %q", errs.CodeOf(err), errs.CodeNoDefaultOrg)
	}
}
