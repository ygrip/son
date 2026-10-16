package errs

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type Class int

const (
	Config Class = 2
	Build  Class = 3
	API    Class = 4
	Local  Class = 5
)

type Error struct {
	Class       Class
	Code        Code
	Message     string
	Remediation string
	Cause       error
}

func (e *Error) Error() string {
	message := Redact(e.Message)
	if e.Remediation == "" {
		return message
	}
	return message + "\n\n" + e.Remediation
}

func (e *Error) Unwrap() error { return e.Cause }

func New(class Class, message, remediation string, cause error) *Error {
	return &Error{Class: class, Message: message, Remediation: remediation, Cause: cause}
}

// Code is a stable, machine-readable error identifier shared by human output,
// JSON, and MCP error results.
type Code string

const (
	CodeOrgNotFound        Code = "ORG_NOT_FOUND"
	CodeOrgAlreadyExists   Code = "ORG_ALREADY_EXISTS"
	CodeNoDefaultOrg       Code = "NO_DEFAULT_ORG"
	CodeInvalidOrgConfig   Code = "INVALID_ORG_CONFIG"
	CodeTokenNotAvailable  Code = "TOKEN_NOT_AVAILABLE"
	CodeAuthFailed         Code = "AUTH_FAILED"
	CodeSonarUnreachable   Code = "SONAR_UNREACHABLE"
	CodeProjectNotFound    Code = "PROJECT_NOT_FOUND"
	CodeBranchUnsupported  Code = "BRANCH_UNSUPPORTED"
	CodePRUnsupported      Code = "PR_UNSUPPORTED"
	CodeProfileNotFound    Code = "PROFILE_NOT_FOUND"
	CodeRuleNotFound       Code = "RULE_NOT_FOUND"
	CodeHotspotUnsupported Code = "HOTSPOT_UNSUPPORTED"
	CodeConfigReloadFailed Code = "CONFIG_RELOAD_FAILED"
)

// NewCoded is New with a stable Code attached.
func NewCoded(class Class, code Code, message, remediation string, cause error) *Error {
	return &Error{Class: class, Code: code, Message: message, Remediation: remediation, Cause: cause}
}

// CodeOf returns the stable Code carried by err, or "" if err is nil or not
// an *Error with a Code set.
func CodeOf(err error) Code {
	var typed *Error
	if errors.As(err, &typed) {
		return typed.Code
	}
	return ""
}

// JSONError is the stable shape for machine-facing error output (CLI --json
// and MCP tool errors share this shape).
type JSONError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

// ToJSON renders err into the stable JSON error shape, redacting message
// content the same way human-readable output is redacted.
func ToJSON(err error) JSONError {
	var typed *Error
	if errors.As(err, &typed) {
		return JSONError{Code: string(typed.Code), Message: Redact(typed.Message), Hint: typed.Remediation}
	}
	if err == nil {
		return JSONError{}
	}
	return JSONError{Message: Redact(err.Error())}
}

func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var typed *Error
	if errors.As(err, &typed) {
		return int(typed.Class)
	}
	if errors.Is(err, context.Canceled) {
		return int(Local)
	}
	return int(Local)
}

var tokenPattern = regexp.MustCompile(`(?i)(bearer\s+|sonar[_\.-]?token[=:]\s*|token[=:]\s*)([A-Za-z0-9._~+/-]{8,})`)

func Redact(value string) string {
	value = tokenPattern.ReplaceAllString(value, "$1[REDACTED]")
	if parsed, err := url.Parse(value); err == nil && parsed.User != nil {
		parsed.User = url.UserPassword("[REDACTED]", "[REDACTED]")
		return parsed.String()
	}
	return strings.ReplaceAll(value, "Authorization:", "Authorization: [REDACTED]")
}

func Wrap(class Class, message, remediation string, cause error) error {
	if cause == nil {
		return New(class, message, remediation, nil)
	}
	return New(class, fmt.Sprintf("%s: %s", message, Redact(cause.Error())), remediation, cause)
}
