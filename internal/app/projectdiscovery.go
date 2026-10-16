package app

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
)

// discoverProjectCandidate returns the best local guess for a Sonar project
// name/key when none was configured explicitly (no --project, env var, or
// sonar-project.properties sonar.projectKey). It checks fastest, most
// specific signals first: Maven pom.xml artifactId, then Gradle
// settings.gradle(.kts) rootProject.name, then finally the repository
// directory name. Only files that already exist at root are read — no
// directory walks, no network calls — so client.Check (in Scan/Doctor)
// remains the single, unavoidable network round trip in the resolution
// path; this only improves the guess handed to it.
func discoverProjectCandidate(root string) string {
	if name := mavenArtifactID(root); name != "" {
		return name
	}
	if name := gradleRootProjectName(root); name != "" {
		return name
	}
	return filepath.Base(root)
}

// pomProject decodes only the top-level <project><artifactId>. Because
// encoding/xml struct tags without a ">" path match direct children of the
// struct's element only, this does not pick up a nested
// <parent><artifactId> or a <dependencies> entry's artifactId.
type pomProject struct {
	ArtifactID string `xml:"artifactId"`
}

func mavenArtifactID(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "pom.xml"))
	if err != nil {
		return ""
	}
	var pom pomProject
	if err := xml.Unmarshal(data, &pom); err != nil {
		return ""
	}
	return pom.ArtifactID
}

// gradleRootProjectNamePattern matches `rootProject.name = 'x'` or `= "x"`,
// which is identical syntax in both settings.gradle (Groovy) and
// settings.gradle.kts (Kotlin DSL) for this one line.
var gradleRootProjectNamePattern = regexp.MustCompile(`(?m)^\s*rootProject\.name\s*=\s*['"]([^'"]+)['"]`)

func gradleRootProjectName(root string) string {
	for _, name := range []string{"settings.gradle", "settings.gradle.kts"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue
		}
		if match := gradleRootProjectNamePattern.FindSubmatch(data); match != nil {
			return string(match[1])
		}
	}
	return ""
}
