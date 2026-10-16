package hook

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ygrip/son/internal/errs"
	gitops "github.com/ygrip/son/internal/git"
)

func InstallPrePush(ctx context.Context, repositoryPath, target, onlyBranch string) (string, error) {
	repo, err := gitops.Discover(ctx, repositoryPath)
	if err != nil {
		return "", err
	}
	scanCommand := "exec son scan --strict-lines"
	if target != "" {
		scanCommand += " --target " + shellQuote(target)
	}
	branchFilter := ""
	if onlyBranch != "" {
		branchFilter = fmt.Sprintf(`pattern=%s
matched=0
while read -r local_ref local_sha remote_ref remote_sha; do
  branch=${remote_ref#refs/heads/}
  case "$branch" in
    $pattern) matched=1 ;;
  esac
done
if [ "$matched" -ne 1 ]; then
  exit 0
fi
`, shellQuote(onlyBranch))
	}
	path := filepath.Join(repo.GitDir, "hooks", "pre-push")
	if _, err := os.Lstat(path); err == nil {
		return "", errs.New(errs.Config, "pre-push hook already exists", "Son never overwrites an existing hook. Merge this command into the existing hook or remove it deliberately before retrying.", nil)
	} else if !os.IsNotExist(err) {
		return "", errs.Wrap(errs.Local, "cannot inspect pre-push hook", "Check Git hook directory permissions and retry.", err)
	}
	content := fmt.Sprintf(`#!/bin/sh
# Installed by Son. Set SONAR_SKIP_HOOKS=1 to bypass once.
if [ "${SONAR_SKIP_HOOKS:-}" = "1" ]; then
  exit 0
fi
if ! command -v son >/dev/null 2>&1; then
  printf 'Son pre-push scan skipped: son is not on PATH.\n' >&2
  exit 0
fi
%s%s
`, branchFilter, scanCommand)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		return "", errs.Wrap(errs.Local, "cannot install pre-push hook", "Check Git hook directory permissions and retry.", err)
	}
	return path, nil
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }
