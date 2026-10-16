package app

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func TestDiscoverProjectCandidateFromMavenPomIgnoresParentArtifactID(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pom.xml"), `<?xml version="1.0"?>
<project>
  <parent>
    <artifactId>parent-artifact</artifactId>
  </parent>
  <artifactId>my-service</artifactId>
</project>`)

	if got := discoverProjectCandidate(root); got != "my-service" {
		t.Fatalf("discoverProjectCandidate = %q, want %q (must not pick up <parent> artifactId)", got, "my-service")
	}
}

func TestDiscoverProjectCandidateFromGradleGroovySingleQuote(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "settings.gradle"), "rootProject.name = 'my-gradle-app'\n")

	if got := discoverProjectCandidate(root); got != "my-gradle-app" {
		t.Fatalf("discoverProjectCandidate = %q, want %q", got, "my-gradle-app")
	}
}

func TestDiscoverProjectCandidateFromGradleGroovyDoubleQuote(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "settings.gradle"), `rootProject.name = "my-gradle-app"`+"\n")

	if got := discoverProjectCandidate(root); got != "my-gradle-app" {
		t.Fatalf("discoverProjectCandidate = %q, want %q", got, "my-gradle-app")
	}
}

func TestDiscoverProjectCandidateFromGradleKotlinDSL(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "settings.gradle.kts"), `rootProject.name = "my-kotlin-app"`+"\n")

	if got := discoverProjectCandidate(root); got != "my-kotlin-app" {
		t.Fatalf("discoverProjectCandidate = %q, want %q", got, "my-kotlin-app")
	}
}

func TestDiscoverProjectCandidateFallsBackToDirectoryName(t *testing.T) {
	root := filepath.Join(t.TempDir(), "demo-project")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	if got := discoverProjectCandidate(root); got != "demo-project" {
		t.Fatalf("discoverProjectCandidate = %q, want %q", got, "demo-project")
	}
}

func TestDiscoverProjectCandidatePrefersMavenOverGradle(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pom.xml"), `<project><artifactId>maven-wins</artifactId></project>`)
	writeFile(t, filepath.Join(root, "settings.gradle"), "rootProject.name = 'gradle-loses'\n")

	if got := discoverProjectCandidate(root); got != "maven-wins" {
		t.Fatalf("discoverProjectCandidate = %q, want %q (Maven must win, mirroring scanner.Detect's mode precedence)", got, "maven-wins")
	}
}
