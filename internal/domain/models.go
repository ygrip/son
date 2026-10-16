package domain

import "time"

type Provider string

const (
	ProviderAuto   Provider = "auto"
	ProviderServer Provider = "server"
	ProviderCloud  Provider = "cloud"
)

type Mode string

const (
	ModeAuto    Mode = "auto"
	ModeMaven   Mode = "maven"
	ModeGradle  Mode = "gradle"
	ModeGeneric Mode = "generic"
)

type SourceRef struct {
	Branch string `json:"branch"`
	SHA    string `json:"sha"`
}

type TargetRef struct {
	Name string `json:"name"`
	SHA  string `json:"sha"`
}

type SnapshotRef struct {
	SHA string `json:"sha"`
}

type DiffSummary struct {
	FilesChanged int `json:"filesChanged"`
	AddedLines   int `json:"addedLines"`
	DeletedLines int `json:"deletedLines"`
}

type LineRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type FileDiff struct {
	Path        string      `json:"path"`
	AddedRanges []LineRange `json:"addedRanges"`
}

type DiffResult struct {
	Source   SourceRef   `json:"source"`
	Target   TargetRef   `json:"target"`
	Snapshot SnapshotRef `json:"snapshot"`
	Summary  DiffSummary `json:"summary"`
	Files    []FileDiff  `json:"files"`
}

type Issue struct {
	Rule      string `json:"rule"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Component string `json:"component"`
	Path      string `json:"path,omitempty"`
	Line      *int   `json:"line,omitempty"`
	StartLine *int   `json:"startLine,omitempty"`
	EndLine   *int   `json:"endLine,omitempty"`
	Type      string `json:"type"`
}

type QualityGate struct {
	Status string `json:"status"`
}

type CleanupWarning struct {
	Message string `json:"message"`
}

type ScanResult struct {
	Provider        Provider         `json:"provider"`
	Source          SourceRef        `json:"source"`
	Target          TargetRef        `json:"target"`
	Snapshot        SnapshotRef      `json:"snapshot"`
	Diff            DiffSummary      `json:"diff"`
	QualityGate     QualityGate      `json:"qualityGate"`
	Issues          []Issue          `json:"issues"`
	TemporaryBranch string           `json:"temporaryBranch"`
	PullRequest     string           `json:"pullRequest,omitempty"`
	CleanupWarnings []CleanupWarning `json:"cleanupWarnings,omitempty"`
	Passed          bool             `json:"passed"`
	TemporaryPath   string           `json:"temporaryPath,omitempty"`
	VerboseLog      string           `json:"-"`
}
type CheckStatus string

const (
	CheckOK   CheckStatus = "ok"
	CheckFail CheckStatus = "fail"
	CheckSkip CheckStatus = "skip"
)

type DoctorCheck struct {
	Name        string      `json:"name"`
	Status      CheckStatus `json:"status"`
	Message     string      `json:"message"`
	Remediation string      `json:"remediation,omitempty"`
}

type DoctorResult struct {
	Checks []DoctorCheck `json:"checks"`
	Ready  bool          `json:"ready"`
}

type TaskStatus struct {
	ID         string
	AnalysisID string
	Status     string
	FinishedAt time.Time
}

type TokenType string

const (
	TokenEnv      TokenType = "env"
	TokenKeychain TokenType = "keychain"
	TokenPlain    TokenType = "plain"
)

// TokenRef is a reference to a secret, never the secret itself. Value holds
// the reference (an env var name, a keychain service/account string, or a
// plaintext token) and is deliberately excluded from JSON encoding — callers
// that need a safe display string must use a redacting helper instead.
type TokenRef struct {
	Type  TokenType `json:"type"`
	Value string    `json:"-"`
}

// OrgContext is a resolved connection context for one named Son organization.
type OrgContext struct {
	Name         string
	Provider     Provider
	URL          string
	Organization string
	Token        TokenRef
}

type OrgListEntry struct {
	Name     string   `json:"name"`
	Provider Provider `json:"provider"`
	URL      string   `json:"url"`
	Default  bool     `json:"default"`
	Status   string   `json:"status"`
}

type OrgShowToken struct {
	Type      TokenType `json:"type"`
	Reference string    `json:"reference"`
	Available bool      `json:"available"`
}

type OrgShow struct {
	Name         string       `json:"name"`
	Provider     Provider     `json:"provider"`
	URL          string       `json:"url"`
	Organization string       `json:"organization,omitempty"`
	Token        OrgShowToken `json:"token"`
	Default      bool         `json:"default"`
}
