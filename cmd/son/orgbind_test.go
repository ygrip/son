package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/ygrip/son/internal/projectbind"
)

// setupBindOrg registers a minimal "work" org so org bind has something
// valid to bind to.
func setupBindOrg(t *testing.T) {
	t.Helper()
	withTempConfig(t)
	server := authServer(t, true, http.StatusOK)
	var out, errOut bytes.Buffer
	args := []string{"work", "--non-interactive", "--type", "server", "--url", server.URL, "--token", "secret"}
	if code := orgSetup(context.Background(), args, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("orgSetup: %s", errOut.String())
	}
}

func TestOrgBindUnbindCurrentTargetDir(t *testing.T) {
	setupBindOrg(t)
	target := t.TempDir()

	unrelated := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(unrelated); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	var out, errOut bytes.Buffer
	if code := orgBind([]string{"work", "--dir", target}, &out, &errOut); code != 0 {
		t.Fatalf("orgBind exit=%d stderr=%s", code, errOut.String())
	}

	if _, ok, err := projectbind.Load(target); err != nil || !ok {
		t.Fatalf("expected .son.toml at target dir %q, ok=%v err=%v", target, ok, err)
	}
	if _, ok, _ := projectbind.Load(unrelated); ok {
		t.Fatalf("expected no .son.toml written at cwd %q", unrelated)
	}

	out.Reset()
	errOut.Reset()
	if code := orgCurrent(context.Background(), []string{"--dir", target, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("orgCurrent exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"name": "work"`) {
		t.Fatalf("output = %s", out.String())
	}

	out.Reset()
	errOut.Reset()
	if code := orgUnbind([]string{"--dir", target}, &out, &errOut); code != 0 {
		t.Fatalf("orgUnbind exit=%d stderr=%s", code, errOut.String())
	}
	if _, ok, _ := projectbind.Load(target); ok {
		t.Fatalf("expected .son.toml removed from target dir %q", target)
	}
}
