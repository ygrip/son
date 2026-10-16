package report

import (
	"fmt"
	"io"

	"github.com/ygrip/son/internal/domain"
)

func Security(writer io.Writer, result domain.SecurityResult) {
	fmt.Fprintf(writer, "Vulnerabilities (%d)\n", len(result.Vulnerabilities))
	for _, issue := range result.Vulnerabilities {
		location := issue.File
		if issue.Line != nil {
			location += fmt.Sprintf(":%d", *issue.Line)
		}
		fmt.Fprintf(writer, "  %s  %s  %s\n  %s\n  %s\n", issue.Key, issue.Severity, issue.Rule, location, issue.Message)
	}
	fmt.Fprintf(writer, "\nHotspots (%d)\n", len(result.Hotspots))
	for _, hotspot := range result.Hotspots {
		location := hotspot.File
		if hotspot.Line != nil {
			location += fmt.Sprintf(":%d", *hotspot.Line)
		}
		fmt.Fprintf(writer, "  %s  %s  %s\n  %s\n  %s\n", hotspot.Key, hotspot.Status, hotspot.Rule, location, hotspot.Message)
	}
}

func SecurityIssue(writer io.Writer, issue domain.SecurityIssue) {
	location := issue.File
	if issue.Line != nil {
		location += fmt.Sprintf(":%d", *issue.Line)
	}
	fmt.Fprintf(writer, "Key      %s\nRule     %s\nSeverity %s\nStatus   %s\nLocation %s\n\n%s\n", issue.Key, issue.Rule, issue.Severity, issue.Status, location, issue.Message)
}

func Hotspot(writer io.Writer, hotspot domain.SecurityHotspot) {
	location := hotspot.File
	if hotspot.Line != nil {
		location += fmt.Sprintf(":%d", *hotspot.Line)
	}
	fmt.Fprintf(writer, "Key                       %s\nRule                      %s\nStatus                    %s\nVulnerability probability %s\nLocation                  %s\n\n%s\n", hotspot.Key, hotspot.Rule, hotspot.Status, hotspot.VulnerabilityProbability, location, hotspot.Message)
}
