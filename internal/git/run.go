package git

import (
	"context"
	"os"
	"os/exec"
	"strings"

	"github.com/ygrip/son/internal/errs"
)

func run(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, "git", args...)
	command.Dir = dir
	command.Env = append(os.Environ(), env...)
	output, err := command.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errs.New(errs.Local, "git "+strings.Join(args, " ")+" failed: "+strings.TrimSpace(string(output)), "Inspect repository state and retry.", err)
	}
	return string(output), nil
}
