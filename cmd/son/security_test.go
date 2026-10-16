package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestSecurityCommandEndToEnd(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := securityCommand(context.Background(), []string{"--json"}, &out, &errOut); code != 0 {
		t.Fatalf("securityCommand exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "H1") {
		t.Fatalf("output = %s, want hotspot H1 present", out.String())
	}
	if !strings.Contains(out.String(), "vulnerabilities") {
		t.Fatalf("output = %s, want vulnerabilities field present", out.String())
	}
}

func TestSecurityCommandPassesStatusFilter(t *testing.T) {
	server := queryFakeSonar(t, "FALSE_POSITIVE,ACCEPTED")
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := securityCommand(context.Background(), []string{"--issues", "--status", "false_positive, accepted", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("securityCommand exit=%d stderr=%s", code, errOut.String())
	}
}

func TestSecurityIssueCommandEndToEnd(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := securityCommand(context.Background(), []string{"issue", "AZ1", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("security issue exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "AZ1") {
		t.Fatalf("output = %s", out.String())
	}
}

func TestHotspotCommandEndToEnd(t *testing.T) {
	server := queryFakeSonar(t)
	setupQueryOrg(t, server.URL)
	withRepoProperties(t)

	var out, errOut bytes.Buffer
	if code := hotspotCommand(context.Background(), []string{"H1", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("hotspotCommand exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "H1") {
		t.Fatalf("output = %s", out.String())
	}
}
