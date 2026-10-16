package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

type Snapshot struct {
	SHA       string
	TempDir   string
	IndexPath string
	ObjectDir string
}

func CreateSnapshot(ctx context.Context, repo *Repository) (*Snapshot, error) {
	tempDir, err := os.MkdirTemp("", "son-snapshot-")
	if err != nil {
		return nil, errs.Wrap(errs.Local, "cannot create temporary snapshot storage", "Check available temporary disk space.", err)
	}
	cleanup := func(cause error) (*Snapshot, error) { _ = os.RemoveAll(tempDir); return nil, cause }
	indexPath := filepath.Join(tempDir, "index")
	if bytes, err := os.ReadFile(repo.IndexPath); err == nil {
		if err := os.WriteFile(indexPath, bytes, 0o600); err != nil {
			return cleanup(errs.Wrap(errs.Local, "cannot seed alternate index", "Check temporary directory permissions.", err))
		}
	}
	objectDir := filepath.Join(tempDir, "objects")
	if err := os.MkdirAll(objectDir, 0o700); err != nil {
		return cleanup(errs.Wrap(errs.Local, "cannot create temporary object storage", "Check temporary directory permissions.", err))
	}
	env := []string{
		"GIT_INDEX_FILE=" + indexPath,
		"GIT_OBJECT_DIRECTORY=" + objectDir,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + repo.ObjectDir,
	}
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		if _, err := run(ctx, repo.Root, env, "read-tree", "HEAD"); err != nil {
			return cleanup(err)
		}
	}
	if _, err := run(ctx, repo.Root, env, "add", "-A"); err != nil {
		return cleanup(err)
	}
	tree, err := run(ctx, repo.Root, env, "write-tree")
	if err != nil {
		return cleanup(err)
	}
	parentTime, err := run(ctx, repo.Root, nil, "show", "-s", "--format=%ct", "HEAD")
	if err != nil {
		return cleanup(err)
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(parentTime), 10, 64)
	if err != nil {
		return cleanup(errs.Wrap(errs.Local, "cannot read parent commit time", "Repair repository metadata and retry.", err))
	}
	commitTime := time.Unix(seconds+1, 0).UTC().Format("2006-01-02T15:04:05Z")
	env = append(env,
		"GIT_AUTHOR_NAME=son", "GIT_AUTHOR_EMAIL=son@localhost", "GIT_COMMITTER_NAME=son", "GIT_COMMITTER_EMAIL=son@localhost",
		"GIT_AUTHOR_DATE="+commitTime, "GIT_COMMITTER_DATE="+commitTime,
	)
	commit, err := run(ctx, repo.Root, env, "commit-tree", strings.TrimSpace(tree), "-p", repo.Head, "-m", "son temporary snapshot")
	if err != nil {
		return cleanup(err)
	}
	snapshot := &Snapshot{SHA: strings.TrimSpace(commit), TempDir: tempDir, IndexPath: indexPath, ObjectDir: objectDir}
	if err := repo.ConfirmUnchanged(ctx); err != nil {
		_ = snapshot.Cleanup()
		return nil, err
	}
	return snapshot, nil
}

func (s *Snapshot) Domain() domain.SnapshotRef { return domain.SnapshotRef{SHA: s.SHA} }
func (s *Snapshot) Cleanup() error             { return os.RemoveAll(s.TempDir) }
func (s *Snapshot) String() string             { return fmt.Sprintf("snapshot %s", s.SHA) }
