package errs

import (
	"strings"
	"testing"
)

func TestRedactSecrets(t *testing.T) {
	inputs := []string{
		"Authorization: Bearer secret-token-value",
		"-Dsonar.token=secret-token-value",
		"https://user:password@example.test/api",
		"token=secret-token-value",
	}
	for _, input := range inputs {
		if output := Redact(input); strings.Contains(output, "secret-token-value") || strings.Contains(output, "password") {
			t.Fatalf("secret leaked: %q", output)
		}
	}
}

func TestExitCode(t *testing.T) {
	if got := ExitCode(New(Build, "failed", "", nil)); got != 3 {
		t.Fatalf("got %d", got)
	}
}

func TestNewCodedPreservesClassAndCode(t *testing.T) {
	err := NewCoded(Config, CodeOrgNotFound, "organization \"work\" does not exist", "Run `son org list`.", nil)
	if ExitCode(err) != int(Config) {
		t.Fatalf("ExitCode = %d, want %d", ExitCode(err), Config)
	}
	if CodeOf(err) != CodeOrgNotFound {
		t.Fatalf("CodeOf = %q, want %q", CodeOf(err), CodeOrgNotFound)
	}
	if CodeOf(New(Build, "failed", "", nil)) != "" {
		t.Fatalf("CodeOf(uncoded error) should be empty")
	}
	if CodeOf(nil) != "" {
		t.Fatalf("CodeOf(nil) should be empty")
	}
}

func TestToJSONRedacts(t *testing.T) {
	err := NewCoded(API, CodeAuthFailed, "auth failed: token=secret-token-value", "Check SONAR_TOKEN.", nil)
	jsonErr := ToJSON(err)
	if jsonErr.Code != string(CodeAuthFailed) {
		t.Fatalf("Code = %q, want %q", jsonErr.Code, CodeAuthFailed)
	}
	if jsonErr.Hint != "Check SONAR_TOKEN." {
		t.Fatalf("Hint = %q", jsonErr.Hint)
	}
	if strings.Contains(jsonErr.Message, "secret-token-value") {
		t.Fatalf("secret leaked in JSON error message: %q", jsonErr.Message)
	}
}
