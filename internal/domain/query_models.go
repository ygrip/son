package domain

// This file holds the read-only query/security/profile/rule surface added
// for named organizations and multiple connections.
// These types are deliberately distinct from the scan-time types
// in models.go (Issue, QualityGate, ScanResult): they serve a different,
// already-documented JSON contract and must not be merged or reused.

// Capabilities reports what a Sonar instance supports, detected via direct
// endpoint probes rather than a user-declared edition (§15).
type Capabilities struct {
	Provider            Provider `json:"provider"`
	ServerVersion       string   `json:"serverVersion,omitempty"`
	BranchAnalysis      string   `json:"branchAnalysis"` // "true" | "false" | "unknown"
	PullRequestAnalysis string   `json:"pullRequestAnalysis"`
	SecurityHotspots    bool     `json:"securityHotspots"`
	QualityProfilesAPI  bool     `json:"qualityProfilesApi"`
	RulesAPI            bool     `json:"rulesApi"`
	APIGeneration       string   `json:"apiGeneration"`
}

// Ref identifies a branch or pull request query target. Type is "branch" or
// "pull_request"; the two are mutually exclusive in every caller.
type Ref struct {
	Type string `json:"type,omitempty"`
	Name string `json:"name,omitempty"` // branch name
	Key  string `json:"key,omitempty"`  // PR key/number
}

// Project is a resolved Sonar project identity.
type Project struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type OverviewMetrics struct {
	Bugs            int     `json:"bugs"`
	Vulnerabilities int     `json:"vulnerabilities"`
	CodeSmells      int     `json:"codeSmells"`
	Coverage        float64 `json:"coverage"`
	Duplication     float64 `json:"duplication"`
}

type NewCodeMetrics struct {
	Issues   int     `json:"issues"`
	Coverage float64 `json:"coverage"`
}

// ProjectOverview is the son_overview / `son overview` result.
// QualityGate is deliberately a bare status string, not the scan-time
// QualityGate struct.
type ProjectOverview struct {
	SchemaVersion int             `json:"schemaVersion"`
	Org           string          `json:"org,omitempty"`
	Project       string          `json:"project"`
	Ref           Ref             `json:"ref"`
	QualityGate   string          `json:"qualityGate"`
	Metrics       OverviewMetrics `json:"metrics"`
	NewCode       NewCodeMetrics  `json:"newCode"`
}

// QueryIssue is the son_issues / `son issues` per-issue shape,
// distinct from the scan-time Issue type.
type QueryIssue struct {
	Key      string `json:"key"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Type     string `json:"type"`
	Message  string `json:"message"`
	File     string `json:"file"`
	Line     *int   `json:"line,omitempty"`
	Status   string `json:"status"`
	NewCode  bool   `json:"newCode,omitempty"`
}

// SecurityIssue is a vulnerability entry in `son security` (§19).
type SecurityIssue struct {
	Key      string `json:"key"`
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	File     string `json:"file"`
	Line     *int   `json:"line,omitempty"`
	Status   string `json:"status"`
}

// SecurityHotspot is a security hotspot entry in `son security` (§19).
type SecurityHotspot struct {
	Key                      string `json:"key"`
	Rule                     string `json:"rule"`
	Message                  string `json:"message"`
	File                     string `json:"file"`
	Line                     *int   `json:"line,omitempty"`
	Status                   string `json:"status"` // TO_REVIEW | REVIEWED
	VulnerabilityProbability string `json:"vulnerabilityProbability,omitempty"`
}

type SecurityResult struct {
	SchemaVersion   int               `json:"schemaVersion"`
	Project         string            `json:"project"`
	Vulnerabilities []SecurityIssue   `json:"vulnerabilities"`
	Hotspots        []SecurityHotspot `json:"hotspots"`
}

// QualityProfileSummary is a compact profile reference used by `son profile
// list|project|export` and the progressive MCP retrieval flow (§20, §22).
type QualityProfileSummary struct {
	Language string `json:"language"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	Rules    int    `json:"rules"`
}

// RuleSummary is a compact rule reference returned by profile rule listing
// and rule search (§21, §22).
type RuleSummary struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Active   bool   `json:"active"`
	Severity string `json:"severity"`
}

// Rule is the full effective rule detail returned by `son rule get` (§21).
type Rule struct {
	Key             string            `json:"key"`
	Name            string            `json:"name"`
	Active          bool              `json:"active"`
	Language        string            `json:"language"`
	Parameters      map[string]string `json:"parameters,omitempty"`
	Severity        string            `json:"severity"`
	SoftwareQuality string            `json:"softwareQuality,omitempty"`
	Tags            []string          `json:"tags,omitempty"`
	Description     string            `json:"description,omitempty"`
	Remediation     string            `json:"remediation,omitempty"`
}

// ProfileExport is the `son profile export` result (§20).
type ProfileExport struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Project       string                  `json:"project"`
	Org           string                  `json:"org,omitempty"`
	Profiles      []QualityProfileSummary `json:"profiles"`
}
