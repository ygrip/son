package hook

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallPrePushDoesNotOverwriteExistingHook(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-b", "main")
	git(t, root, "config", "user.name", "Test")
	git(t, root, "config", "user.email", "test@example.test")
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "file.txt")
	git(t, root, "commit", "-m", "initial")
	path, err := InstallPrePush(context.Background(), root, "main", "release/**")
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "pattern='release/**'") || !strings.Contains(string(content), "exec son scan --strict-lines --target 'main'") {
		t.Fatalf("unexpected hook: %s", content)
	}
	if _, err := InstallPrePush(context.Background(), root, "main", "release/**"); err == nil {
		t.Fatal("existing hook was not protected")
	}
}

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = root
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
}
