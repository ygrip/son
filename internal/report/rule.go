package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/ygrip/son/internal/domain"
)

func Rule(writer io.Writer, rule domain.Rule) {
	fmt.Fprintf(writer, "Key      %s\nName     %s\nLanguage %s\nActive   %t\nSeverity %s\n", rule.Key, rule.Name, rule.Language, rule.Active, rule.Severity)
	if rule.SoftwareQuality != "" {
		fmt.Fprintf(writer, "Software quality %s\n", rule.SoftwareQuality)
	}
	if len(rule.Tags) > 0 {
		fmt.Fprintf(writer, "Tags     %s\n", strings.Join(rule.Tags, ", "))
	}
	for key, value := range rule.Parameters {
		fmt.Fprintf(writer, "Param    %s=%s\n", key, value)
	}
	if rule.Description != "" {
		fmt.Fprintf(writer, "\n%s\n", rule.Description)
	}
}

func RuleSearchResults(writer io.Writer, rules []domain.RuleSummary) {
	if len(rules) == 0 {
		fmt.Fprintln(writer, "No matching rules.")
		return
	}
	for _, rule := range rules {
		fmt.Fprintf(writer, "%-20s %-10s %s\n", rule.Key, rule.Severity, rule.Name)
	}
}
