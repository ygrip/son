package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

type Repository struct {
	Root      string
	GitDir    string
	CommonDir string
	ObjectDir string
	IndexPath string
	Branch    string
	Head      string
	Status    string
	IndexHash string
}

type Target struct {
	Name string
	SHA  string
}

func (t Target) BranchName() string {
	name := strings.TrimPrefix(t.Name, "refs/heads/")
	return strings.TrimPrefix(name, "refs/remotes/origin/")
}

func Discover(ctx context.Context, path string) (*Repository, error) {
	root, err := run(ctx, path, nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, errs.New(errs.Config, "not a Git repository", "Run Son inside a normal Git working tree.", err)
	}
	root = strings.TrimSpace(root)
	branch, err := run(ctx, root, nil, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil || strings.TrimSpace(branch) == "" {
		return nil, errs.New(errs.Config, "detached or unborn HEAD is unsupported", "Checkout a named branch with at least one commit, then retry.", err)
	}
	shallow, err := run(ctx, root, nil, "rev-parse", "--is-shallow-repository")
	if err != nil || strings.TrimSpace(shallow) != "false" {
		return nil, errs.New(errs.Config, "shallow repository is unsupported", "Fetch complete history, for example: git fetch --unshallow.", err)
	}
	unmerged, err := run(ctx, root, nil, "ls-files", "-u")
	if err != nil || strings.TrimSpace(unmerged) != "" {
		return nil, errs.New(errs.Config, "repository has unmerged index entries", "Resolve conflicts and stage the resolution before running Son.", err)
	}
	sparse, _ := run(ctx, root, nil, "config", "--bool", "core.sparseCheckout")
	if strings.TrimSpace(sparse) == "true" {
		return nil, errs.New(errs.Config, "sparse checkout is unsupported", "Disable sparse checkout and materialize the full working tree before running Son.", nil)
	}
	submodules, err := run(ctx, root, nil, "submodule", "status", "--recursive")
	if err != nil || strings.TrimSpace(submodules) != "" {
		return nil, errs.New(errs.Config, "repositories with submodules are unsupported", "Remove or fully flatten submodules before running Son.", err)
	}
	gitDir, err := run(ctx, root, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, errs.Wrap(errs.Local, "cannot locate Git directory", "Repair the repository metadata and retry.", err)
	}
	commonDir, err := run(ctx, root, nil, "rev-parse", "--git-common-dir")
	if err != nil {
		return nil, errs.Wrap(errs.Local, "cannot locate Git common directory", "Repair the repository metadata and retry.", err)
	}
	if !filepath.IsAbs(strings.TrimSpace(commonDir)) {
		commonDir = filepath.Join(root, strings.TrimSpace(commonDir))
	}
	objectDir, err := run(ctx, root, nil, "rev-parse", "--git-path", "objects")
	if err != nil {
		return nil, errs.Wrap(errs.Local, "cannot locate Git object directory", "Repair the repository metadata and retry.", err)
	}
	if !filepath.IsAbs(strings.TrimSpace(objectDir)) {
		objectDir = filepath.Join(root, strings.TrimSpace(objectDir))
	}
	indexPath, err := run(ctx, root, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return nil, errs.Wrap(errs.Local, "cannot locate Git index", "Repair the repository metadata and retry.", err)
	}
	if !filepath.IsAbs(strings.TrimSpace(indexPath)) {
		indexPath = filepath.Join(root, strings.TrimSpace(indexPath))
	}
	head, err := run(ctx, root, nil, "rev-parse", "HEAD")
	if err != nil {
		return nil, errs.Wrap(errs.Config, "cannot resolve HEAD", "Create or checkout a normal commit, then retry.", err)
	}
	status, err := run(ctx, root, nil, "status", "--porcelain=v2", "--untracked-files=all")
	if err != nil {
		return nil, errs.Wrap(errs.Local, "cannot inspect repository status", "Repair the repository and retry.", err)
	}
	return &Repository{Root: root, GitDir: strings.TrimSpace(gitDir), CommonDir: strings.TrimSpace(commonDir), ObjectDir: strings.TrimSpace(objectDir), IndexPath: strings.TrimSpace(indexPath), Branch: strings.TrimSpace(branch), Head: strings.TrimSpace(head), Status: status, IndexHash: checksum(indexPath)}, nil
}

func (r *Repository) ConfirmUnchanged(ctx context.Context) error {
	head, err := run(ctx, r.Root, nil, "rev-parse", "HEAD")
	if err != nil || strings.TrimSpace(head) != r.Head {
		return errs.New(errs.Local, "source HEAD changed while Son prepared snapshot", "Stop concurrent repository changes and retry.", err)
	}
	branch, err := run(ctx, r.Root, nil, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil || strings.TrimSpace(branch) != r.Branch {
		return errs.New(errs.Local, "source branch changed while Son prepared snapshot", "Checkout the intended branch and retry.", err)
	}
	status, err := run(ctx, r.Root, nil, "status", "--porcelain=v2", "--untracked-files=all")
	if err != nil || status != r.Status || checksum(r.IndexPath) != r.IndexHash {
		return errs.New(errs.Local, "source state changed while Son prepared snapshot", "Stop concurrent repository changes and retry.", err)
	}
	return nil
}

func (r *Repository) ResolveTarget(ctx context.Context, name string) (Target, error) {
	candidates := []string{}
	if strings.HasPrefix(name, "refs/") {
		candidates = append(candidates, name)
	} else {
		candidates = append(candidates, "refs/heads/"+name, "refs/remotes/origin/"+name)
	}
	for _, candidate := range candidates {
		sha, err := run(ctx, r.Root, nil, "rev-parse", "--verify", candidate+"^{commit}")
		if err == nil {
			sha = strings.TrimSpace(sha)
			if _, err := run(ctx, r.Root, nil, "merge-base", sha, r.Head); err != nil {
				return Target{}, errs.New(errs.Config, "target has no merge base with current branch", "Choose a target from this repository history.", err)
			}
			return Target{Name: name, SHA: sha}, nil
		}
	}
	return Target{}, errs.New(errs.Config, "cannot resolve target branch "+name, "Fetch the target branch or choose another --target value.", nil)
}

// LocalTarget chooses the branch baseline for a scan without --target.
// It includes commits not yet pushed to the branch upstream plus current
// working-tree changes. A repository without upstream or origin fallback
// compares against HEAD and therefore reports the current working-tree diff.
func (r *Repository) LocalTarget(ctx context.Context) (Target, bool, error) {
	upstream, err := run(ctx, r.Root, nil, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if err == nil {
		upstream = strings.TrimSpace(upstream)
		sha, shaErr := run(ctx, r.Root, nil, "rev-parse", "--verify", upstream+"^{commit}")
		if shaErr == nil {
			name := strings.TrimPrefix(upstream, "origin/")
			return Target{Name: name, SHA: strings.TrimSpace(sha)}, true, nil
		}
	}
	defaultRef, err := run(ctx, r.Root, nil, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD")
	if err == nil {
		defaultRef = strings.TrimSpace(defaultRef)
		sha, shaErr := run(ctx, r.Root, nil, "rev-parse", "--verify", defaultRef+"^{commit}")
		if shaErr == nil {
			name := strings.TrimPrefix(defaultRef, "origin/")
			return Target{Name: name, SHA: strings.TrimSpace(sha)}, true, nil
		}
	}
	return Target{Name: r.Branch, SHA: r.Head}, false, nil
}

func (r *Repository) Source() domain.SourceRef {
	return domain.SourceRef{Branch: r.Branch, SHA: r.Head}
}
func (t Target) Domain() domain.TargetRef { return domain.TargetRef{Name: t.Name, SHA: t.SHA} }

func checksum(path string) string {
	bytes, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		return "unreadable"
	}
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:])
}
