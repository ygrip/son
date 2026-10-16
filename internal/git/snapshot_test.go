package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSnapshotAndWorkspaceLeaveSourceUntouched(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	gitTest(t, root, "init", "-b", "main")
	gitTest(t, root, "config", "user.name", "Test")
	gitTest(t, root, "config", "user.email", "test@example.test")
	writeTest(t, filepath.Join(root, "tracked.txt"), "base\n")
	gitTest(t, root, "add", "tracked.txt")
	gitTest(t, root, "commit", "-m", "base")
	gitTest(t, root, "checkout", "-b", "feature")
	writeTest(t, filepath.Join(root, "tracked.txt"), "changed\n")
	writeTest(t, filepath.Join(root, "new.txt"), "new\n")
	repo, err := Discover(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	localTarget, hasRemoteTarget, err := repo.LocalTarget(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if hasRemoteTarget || localTarget.SHA != repo.Head {
		t.Fatalf("unexpected local target: %#v, remote=%v", localTarget, hasRemoteTarget)
	}
	target, err := repo.ResolveTarget(ctx, "main")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := CreateSnapshot(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Cleanup()
	if err := repo.ConfirmUnchanged(ctx); err != nil {
		t.Fatal(err)
	}
	workspace, err := CreateWorkspace(ctx, repo, target, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Cleanup()
	command := exec.Command("git", "rev-parse", "refs/remotes/origin/main")
	command.Dir = workspace.Path
	output, err := command.Output()
	if err != nil || strings.TrimSpace(string(output)) != target.SHA {
		t.Fatalf("workspace target ref = %q, err=%v, want %q", strings.TrimSpace(string(output)), err, target.SHA)
	}
	for _, name := range []string{"tracked.txt", "new.txt"} {
		if _, err := os.Stat(filepath.Join(workspace.Path, name)); err != nil {
			t.Fatalf("workspace missing %s: %v", name, err)
		}
	}
	result, err := Diff(ctx, repo, target, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.FilesChanged != 2 || result.Summary.AddedLines != 2 {
		t.Fatalf("unexpected diff: %#v", result.Summary)
	}
}

func gitTest(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, output)
	}
}
func writeTest(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
