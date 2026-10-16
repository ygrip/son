package scanner

import (
	"net/url"
	"reflect"
	"testing"

	"github.com/ygrip/son/internal/config"
	"github.com/ygrip/son/internal/domain"
)

func TestAnalysisPropertiesBranchMode(t *testing.T) {
	host, _ := url.Parse("https://sonar.example.test")
	request := Request{
		Config:      config.Config{ProjectKey: "project", Provider: domain.ProviderServer, HostURL: host},
		SnapshotSHA: "snapshot",
		Target:      "develop",
		RepoRoot:    "/repo",
	}

	properties, ref, err := analysisProperties(request)
	if err != nil {
		t.Fatal(err)
	}
	if ref.Type != "branch" || ref.Name == "" || ref.Key != "" {
		t.Fatalf("ref=%#v", ref)
	}
	want := []string{
		"sonar.projectKey=project",
		"sonar.branch.name=" + ref.Name,
		"sonar.scm.revision=snapshot",
		"sonar.newCode.referenceBranch=develop",
	}
	if !reflect.DeepEqual(properties, want) {
		t.Fatalf("properties=%#v, want %#v", properties, want)
	}
}

func TestAnalysisPropertiesPullRequestMode(t *testing.T) {
	host, _ := url.Parse("https://sonarcloud.io")
	request := Request{
		Config:       config.Config{ProjectKey: "project", Provider: domain.ProviderCloud, Organization: "org", HostURL: host},
		SnapshotSHA:  "snapshot",
		SourceBranch: "feature/change",
		Target:       "develop",
		PullRequest:  "42",
		RepoRoot:     "/repo",
	}

	properties, ref, err := analysisProperties(request)
	if err != nil {
		t.Fatal(err)
	}
	if ref.Type != "pull_request" || ref.Key != "42" || ref.Name != "" {
		t.Fatalf("ref=%#v", ref)
	}
	want := []string{
		"sonar.projectKey=project",
		"sonar.pullrequest.key=42",
		"sonar.pullrequest.branch=feature/change",
		"sonar.pullrequest.base=develop",
		"sonar.scm.revision=snapshot",
		"sonar.organization=org",
	}
	if !reflect.DeepEqual(properties, want) {
		t.Fatalf("properties=%#v, want %#v", properties, want)
	}
}
