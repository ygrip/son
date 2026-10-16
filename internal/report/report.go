package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ygrip/son/internal/domain"
)

func JSON(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func WriteJSONFile(path string, value any) error {
	directory := filepath.Dir(path)
	file, err := os.CreateTemp(directory, ".son-result-*.json")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if err := JSON(file, value); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
func Scan(writer io.Writer, result domain.ScanResult) {
	fmt.Fprintf(writer, "Source   %s\nTarget   %s\nSnapshot %s\nDiff     %d files, +%d -%d\n\n", result.Source.Branch, result.Target.Name, result.Snapshot.SHA, result.Diff.FilesChanged, result.Diff.AddedLines, result.Diff.DeletedLines)
	if result.PullRequest != "" {
		fmt.Fprintf(writer, "Analysis PR %s\n\n", result.PullRequest)
	}
	if result.Passed {
		fmt.Fprintln(writer, "PASS  no retained issues")
	} else {
		fmt.Fprintf(writer, "FAIL  %d retained issues\n", len(result.Issues))
	}
	for _, issue := range result.Issues {
		location := issue.Path
		if issue.Line != nil {
			location += fmt.Sprintf(":%d", *issue.Line)
		}
		fmt.Fprintf(writer, "\n%s  %s\n%s\n%s\n", issue.Severity, issue.Rule, location, issue.Message)
	}
	fmt.Fprintf(writer, "\nQuality Gate: %s\n", result.QualityGate.Status)
	for _, warning := range result.CleanupWarnings {
		fmt.Fprintf(writer, "Cleanup warning: %s\n", warning.Message)
	}
	if result.TemporaryPath != "" {
		fmt.Fprintf(writer, "Temporary workspace: %s\n", result.TemporaryPath)
	}
}
func Doctor(writer io.Writer, result domain.DoctorResult) {
	for _, check := range result.Checks {
		fmt.Fprintf(writer, "%-20s %s", check.Name, strings.ToUpper(string(check.Status)))
		if check.Message != "" {
			fmt.Fprintf(writer, "  %s", check.Message)
		}
		fmt.Fprintln(writer)
		if check.Remediation != "" {
			fmt.Fprintf(writer, "  %s\n", check.Remediation)
		}
	}
	if result.Ready {
		fmt.Fprintln(writer, "\nReady.")
	} else {
		fmt.Fprintln(writer, "\nNot ready.")
	}
}
