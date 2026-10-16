package report

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

// TestOverviewEnvelopeMatchesSpecShape locks the JSON field names/nesting
// for the public overview response.
func TestOverviewEnvelopeMatchesSpecShape(t *testing.T) {
	overview := domain.ProjectOverview{
		SchemaVersion: 1, Project: "demo-project", Ref: domain.Ref{Type: "branch", Name: "develop"}, QualityGate: "ERROR",
		Metrics: domain.OverviewMetrics{Bugs: 3, Vulnerabilities: 1, CodeSmells: 28, Coverage: 82.4, Duplication: 1.7},
		NewCode: domain.NewCodeMetrics{Issues: 5, Coverage: 91.2},
	}
	var buf bytes.Buffer
	if err := WriteEnvelope(&buf, "work", "demo-project", overview); err != nil {
		t.Fatalf("WriteEnvelope: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if decoded["schemaVersion"] != float64(1) || decoded["org"] != "work" || decoded["project"] != "demo-project" {
		t.Fatalf("envelope = %#v", decoded)
	}
	data, ok := decoded["data"].(map[string]any)
	if !ok {
		t.Fatalf("data field missing or wrong type: %#v", decoded["data"])
	}
	if data["qualityGate"] != "ERROR" {
		t.Fatalf("data.qualityGate = %v, want ERROR (bare string, not an object)", data["qualityGate"])
	}
	metrics, ok := data["metrics"].(map[string]any)
	if !ok || metrics["bugs"] != float64(3) || metrics["coverage"] != 82.4 {
		t.Fatalf("data.metrics = %#v", data["metrics"])
	}
	newCode, ok := data["newCode"].(map[string]any)
	if !ok || newCode["issues"] != float64(5) {
		t.Fatalf("data.newCode = %#v", data["newCode"])
	}
}

// TestQueryIssueJSONMatchesSpecShape locks the field names from §18.
func TestQueryIssueJSONMatchesSpecShape(t *testing.T) {
	line := 82
	issue := domain.QueryIssue{Key: "AZ1", Rule: "java:S3776", Severity: "HIGH", Type: "CODE_SMELL", Message: "Refactor this method...", File: "src/main/java/Foo.java", Line: &line, Status: "OPEN", NewCode: true}
	data, err := json.Marshal(issue)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	for _, field := range []string{"key", "rule", "severity", "type", "message", "file", "line", "status", "newCode"} {
		if _, ok := decoded[field]; !ok {
			t.Fatalf("missing field %q in %#v", field, decoded)
		}
	}
}

// TestSecurityResultMatchesSpecShape locks §19's {vulnerabilities, hotspots}
// shape.
func TestSecurityResultMatchesSpecShape(t *testing.T) {
	result := domain.SecurityResult{SchemaVersion: 1, Project: "demo-project", Vulnerabilities: []domain.SecurityIssue{}, Hotspots: []domain.SecurityHotspot{}}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if _, ok := decoded["vulnerabilities"]; !ok {
		t.Fatalf("missing vulnerabilities field: %#v", decoded)
	}
	if _, ok := decoded["hotspots"]; !ok {
		t.Fatalf("missing hotspots field: %#v", decoded)
	}
}

// TestProfileExportMatchesSpecShape locks §20's profile export shape.
func TestProfileExportMatchesSpecShape(t *testing.T) {
	export := domain.ProfileExport{
		SchemaVersion: 1, Project: "demo-project", Org: "work",
		Profiles: []domain.QualityProfileSummary{{Language: "go", Key: "p1", Name: "Sonar way", Rules: 42}},
	}
	data, err := json.Marshal(export)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if decoded["schemaVersion"] != float64(1) || decoded["project"] != "demo-project" || decoded["org"] != "work" {
		t.Fatalf("export = %#v", decoded)
	}
	profiles, ok := decoded["profiles"].([]any)
	if !ok || len(profiles) != 1 {
		t.Fatalf("profiles = %#v", decoded["profiles"])
	}
	profile, ok := profiles[0].(map[string]any)
	if !ok || profile["key"] != "p1" || profile["language"] != "go" || profile["rules"] != float64(42) {
		t.Fatalf("profile = %#v", profiles[0])
	}
}

// TestRuleSummaryMatchesSpecShape locks §21's compact rule shape used by
// profile rule listing and rule search.
func TestRuleSummaryMatchesSpecShape(t *testing.T) {
	summary := domain.RuleSummary{Key: "go:S1", Name: "Bad rule", Active: true, Severity: "MAJOR"}
	data, err := json.Marshal(summary)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	for _, field := range []string{"key", "name", "active", "severity"} {
		if _, ok := decoded[field]; !ok {
			t.Fatalf("missing field %q in %#v", field, decoded)
		}
	}
}

// TestRuleMatchesSpecShape locks §21's full effective rule shape, including
// the effective-severity/parameters merge fields.
func TestRuleMatchesSpecShape(t *testing.T) {
	rule := domain.Rule{
		Key: "go:S1", Name: "Bad rule", Active: true, Language: "go",
		Parameters: map[string]string{"max": "20"}, Severity: "BLOCKER", Tags: []string{"bug"},
		Description: "desc",
	}
	data, err := json.Marshal(rule)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if decoded["severity"] != "BLOCKER" || decoded["language"] != "go" || decoded["active"] != true {
		t.Fatalf("rule = %#v", decoded)
	}
	params, ok := decoded["parameters"].(map[string]any)
	if !ok || params["max"] != "20" {
		t.Fatalf("parameters = %#v", decoded["parameters"])
	}
}

// TestRuleOmitsEmptyOptionalFields checks the omitempty tags on Rule so a
// rule with no params/tags/description doesn't carry noisy nulls/empties in
// the JSON envelope.
func TestRuleOmitsEmptyOptionalFields(t *testing.T) {
	rule := domain.Rule{Key: "go:S1", Name: "Bad rule", Language: "go", Severity: "MINOR"}
	data, err := json.Marshal(rule)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	for _, field := range []string{"parameters", "softwareQuality", "tags", "description", "remediation"} {
		if _, ok := decoded[field]; ok {
			t.Fatalf("field %q present with omitempty and zero value: %#v", field, decoded)
		}
	}
}

// TestErrorEnvelopeMatchesSpecShape locks §24's error envelope shape.
func TestErrorEnvelopeMatchesSpecShape(t *testing.T) {
	err := errs.NewCoded(errs.Config, errs.CodeOrgNotFound, `organization "foo" does not exist.`, "Run `son org list`.", nil)
	var buf bytes.Buffer
	if writeErr := WriteError(&buf, err); writeErr != nil {
		t.Fatalf("WriteError: %v", writeErr)
	}
	var decoded map[string]any
	if unmarshalErr := json.Unmarshal(buf.Bytes(), &decoded); unmarshalErr != nil {
		t.Fatalf("Unmarshal: %v", unmarshalErr)
	}
	if decoded["schemaVersion"] != float64(1) {
		t.Fatalf("schemaVersion = %v", decoded["schemaVersion"])
	}
	errObj, ok := decoded["error"].(map[string]any)
	if !ok {
		t.Fatalf("error field missing or wrong type: %#v", decoded["error"])
	}
	if errObj["code"] != "ORG_NOT_FOUND" || errObj["hint"] != "Run `son org list`." {
		t.Fatalf("error = %#v", errObj)
	}
}
