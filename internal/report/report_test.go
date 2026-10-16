package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygrip/son/internal/domain"
)

func TestWriteJSONFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "scan.json")
	want := domain.ScanResult{Passed: true, TemporaryBranch: "son/local/test"}
	if err := WriteJSONFile(path, want); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "\"passed\": true") || !strings.Contains(string(content), "\"temporaryBranch\": \"son/local/test\"") {
		t.Fatalf("unexpected JSON: %s", content)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%o", info.Mode().Perm())
	}
}

func TestScanReportsPullRequestIdentity(t *testing.T) {
	var output bytes.Buffer
	Scan(&output, domain.ScanResult{PullRequest: "42", Target: domain.TargetRef{Name: "develop"}, Issues: []domain.Issue{}})
	if !strings.Contains(output.String(), "Analysis PR 42") {
		t.Fatalf("output=%q", output.String())
	}
}
