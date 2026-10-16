package report

import (
	"fmt"
	"io"

	"github.com/ygrip/son/internal/domain"
)

func Profiles(writer io.Writer, profiles []domain.QualityProfileSummary) {
	if len(profiles) == 0 {
		fmt.Fprintln(writer, "No quality profiles.")
		return
	}
	for _, profile := range profiles {
		fmt.Fprintf(writer, "%-10s %-20s %s (%d rules)\n", profile.Language, profile.Key, profile.Name, profile.Rules)
	}
}

func ProfileRules(writer io.Writer, rules []domain.RuleSummary) {
	if len(rules) == 0 {
		fmt.Fprintln(writer, "No active rules.")
		return
	}
	for _, rule := range rules {
		fmt.Fprintf(writer, "%-20s %-10s %s\n", rule.Key, rule.Severity, rule.Name)
	}
}
