package report

import (
	"io"

	"github.com/ygrip/son/internal/errs"
)

// Envelope is the stable JSON wrapper for query/security/profile/rule
// commands' --json output. It is used only
// by the query surface — `scan`/`doctor` JSON stays exactly
// as already documented, unchanged, for backward compatibility.
type Envelope struct {
	SchemaVersion int    `json:"schemaVersion"`
	Org           string `json:"org,omitempty"`
	Project       string `json:"project,omitempty"`
	Data          any    `json:"data"`
}

// ErrorEnvelope is the stable JSON error shape shared by CLI --json output
// and MCP tool errors (§24, §28).
type ErrorEnvelope struct {
	SchemaVersion int            `json:"schemaVersion"`
	Error         errs.JSONError `json:"error"`
}

// WriteEnvelope writes data wrapped in the stable Envelope shape.
func WriteEnvelope(w io.Writer, org, project string, data any) error {
	return JSON(w, Envelope{SchemaVersion: 1, Org: org, Project: project, Data: data})
}

// WriteError writes err in the stable ErrorEnvelope shape.
func WriteError(w io.Writer, err error) error {
	return JSON(w, ErrorEnvelope{SchemaVersion: 1, Error: errs.ToJSON(err)})
}
