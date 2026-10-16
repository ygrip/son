package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestDoctorCommandDirFlagTargetsRequestedDirectory(t *testing.T) {
	target := t.TempDir()
	var out, errOut bytes.Buffer

	if code := doctor(context.Background(), []string{"--dir", target}, &out, &errOut); code != 2 {
		t.Fatalf("doctor exit=%d, want 2; stdout=%s stderr=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "Git repository") {
		t.Fatalf("doctor output=%q, want Git repository diagnostic for --dir target", out.String())
	}
}

func TestDoctorCommandRejectsDirAndRepositoryPath(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := doctor(context.Background(), []string{"--dir", t.TempDir(), t.TempDir()}, &out, &errOut); code != 2 {
		t.Fatalf("doctor exit=%d, want 2; stdout=%s stderr=%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "cannot use --dir with repository path") {
		t.Fatalf("doctor stderr=%q, want conflicting path diagnostic", errOut.String())
	}
}

func TestConfigFlagsAcceptPullRequest(t *testing.T) {
	var errOut bytes.Buffer
	flags, request := configFlags("scan", &errOut)
	if err := flags.Parse([]string{"--pr", "42", "--target", "develop"}); err != nil {
		t.Fatal(err)
	}
	if request().PullRequest != "42" || request().Target != "develop" {
		t.Fatalf("request=%#v", request())
	}
}

func TestRunRoutesHookInstallHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), []string{"hook", "install", "--help"}, strings.NewReader(""), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "son hook install pre-push") {
		t.Fatalf("stdout=%q", out.String())
	}
}
