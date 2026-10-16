package report

import (
	"fmt"
	"io"

	"github.com/ygrip/son/internal/domain"
)

func refString(ref domain.Ref) string {
	switch ref.Type {
	case "branch":
		return "branch " + ref.Name
	case "pull_request":
		return "PR " + ref.Key
	default:
		return "default branch"
	}
}

func Overview(writer io.Writer, org string, result domain.ProjectOverview) {
	fmt.Fprintf(writer, "Org          %s\nProject      %s\nRef          %s\nQuality Gate %s\n\n", org, result.Project, refString(result.Ref), result.QualityGate)
	fmt.Fprintf(writer, "Bugs             %d\nVulnerabilities  %d\nCode smells      %d\nCoverage         %.1f%%\nDuplication      %.1f%%\n\n", result.Metrics.Bugs, result.Metrics.Vulnerabilities, result.Metrics.CodeSmells, result.Metrics.Coverage, result.Metrics.Duplication)
	fmt.Fprintf(writer, "New code issues  %d\nNew code coverage %.1f%%\n", result.NewCode.Issues, result.NewCode.Coverage)
}

func Issues(writer io.Writer, issues []domain.QueryIssue) {
	if len(issues) == 0 {
		fmt.Fprintln(writer, "No issues.")
		return
	}
	for _, issue := range issues {
		location := issue.File
		if issue.Line != nil {
			location += fmt.Sprintf(":%d", *issue.Line)
		}
		fmt.Fprintf(writer, "%s  %s  %s  %s\n%s\n%s\n\n", issue.Key, issue.Severity, issue.Status, issue.Rule, location, issue.Message)
	}
}

func Issue(writer io.Writer, issue domain.QueryIssue) {
	location := issue.File
	if issue.Line != nil {
		location += fmt.Sprintf(":%d", *issue.Line)
	}
	fmt.Fprintf(writer, "Key      %s\nRule     %s\nSeverity %s\nType     %s\nStatus   %s\nLocation %s\n\n%s\n", issue.Key, issue.Rule, issue.Severity, issue.Type, issue.Status, location, issue.Message)
}
