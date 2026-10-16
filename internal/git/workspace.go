package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/ygrip/son/internal/errs"
)

type Workspace struct {
	Path   string
	GitDir string
}

func CreateWorkspace(ctx context.Context, repo *Repository, target Target, snapshot *Snapshot) (*Workspace, error) {
	path, err := os.MkdirTemp("", "son-workspace-")
	if err != nil {
		return nil, errs.Wrap(errs.Local, "cannot create temporary analysis workspace", "Check available temporary disk space.", err)
	}
	cleanup := func(cause error) (*Workspace, error) { _ = os.RemoveAll(path); return nil, cause }
	if _, err := run(ctx, path, nil, "init", "--quiet"); err != nil {
		return cleanup(err)
	}
	gitDir := filepath.Join(path, ".git")
	alternates := filepath.Join(gitDir, "objects", "info", "alternates")
	if err := os.MkdirAll(filepath.Dir(alternates), 0o700); err != nil {
		return cleanup(errs.Wrap(errs.Local, "cannot configure workspace object alternates", "Check temporary directory permissions.", err))
	}
	if err := os.WriteFile(alternates, []byte(snapshot.ObjectDir+"\n"+repo.ObjectDir+"\n"), 0o600); err != nil {
		return cleanup(errs.Wrap(errs.Local, "cannot configure workspace object alternates", "Check temporary directory permissions.", err))
	}
	if _, err := run(ctx, path, nil, "update-ref", "refs/son/source", repo.Head); err != nil {
		return cleanup(err)
	}
	if _, err := run(ctx, path, nil, "update-ref", "refs/son/target", target.SHA); err != nil {
		return cleanup(err)
	}
	if _, err := run(ctx, path, nil, "update-ref", "refs/remotes/origin/"+target.BranchName(), target.SHA); err != nil {
		return cleanup(err)
	}
	if _, err := run(ctx, path, nil, "checkout", "--quiet", "--detach", snapshot.SHA); err != nil {
		return cleanup(err)
	}
	return &Workspace{Path: path, GitDir: gitDir}, nil
}

func (w *Workspace) Cleanup() error {
	if err := os.RemoveAll(w.Path); err != nil {
		return errs.Wrap(errs.Local, "cannot remove temporary analysis workspace", "Remove "+w.Path+" manually.", err)
	}
	return nil
}

func (w *Workspace) String() string { return strings.TrimSpace(w.Path) }
