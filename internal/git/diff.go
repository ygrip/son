package git

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ygrip/son/internal/domain"
	"github.com/ygrip/son/internal/errs"
)

var hunkPattern = regexp.MustCompile(`^@@ -(?:\d+)(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func Diff(ctx context.Context, repo *Repository, target Target, snapshot *Snapshot) (domain.DiffResult, error) {
	base := target.SHA + "..." + snapshot.SHA
	env := []string{"GIT_OBJECT_DIRECTORY=" + snapshot.ObjectDir, "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + repo.ObjectDir}
	numstat, err := run(ctx, repo.Root, env, "diff", "--numstat", "--no-renames", base)
	if err != nil {
		return domain.DiffResult{}, err
	}
	summary := domain.DiffSummary{}
	for _, line := range strings.Split(strings.TrimSuffix(numstat, "\n"), "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			return domain.DiffResult{}, errs.New(errs.Local, "cannot parse Git numstat output", "Update Git and retry.", nil)
		}
		summary.FilesChanged++
		if fields[0] != "-" {
			added, parseErr := strconv.Atoi(fields[0])
			if parseErr != nil {
				return domain.DiffResult{}, errs.Wrap(errs.Local, "cannot parse added line count", "Update Git and retry.", parseErr)
			}
			summary.AddedLines += added
		}
		if fields[1] != "-" {
			deleted, parseErr := strconv.Atoi(fields[1])
			if parseErr != nil {
				return domain.DiffResult{}, errs.Wrap(errs.Local, "cannot parse deleted line count", "Update Git and retry.", parseErr)
			}
			summary.DeletedLines += deleted
		}
	}
	patch, err := run(ctx, repo.Root, env, "diff", "--unified=0", "--no-ext-diff", "--no-renames", base)
	if err != nil {
		return domain.DiffResult{}, err
	}
	files, err := parseAddedRanges(patch)
	if err != nil {
		return domain.DiffResult{}, err
	}
	return domain.DiffResult{Source: repo.Source(), Target: target.Domain(), Snapshot: snapshot.Domain(), Summary: summary, Files: files}, nil
}

func parseAddedRanges(patch string) ([]domain.FileDiff, error) {
	byPath := map[string][]domain.LineRange{}
	current := ""
	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "+++ ") {
			path := strings.TrimPrefix(line, "+++ ")
			if path == "/dev/null" {
				current = ""
				continue
			}
			current = strings.TrimPrefix(path, "b/")
			current = filepath.ToSlash(current)
			continue
		}
		match := hunkPattern.FindStringSubmatch(line)
		if len(match) == 0 || current == "" {
			continue
		}
		start, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, err
		}
		count := 1
		if match[2] != "" {
			count, err = strconv.Atoi(match[2])
			if err != nil {
				return nil, err
			}
		}
		if count > 0 {
			byPath[current] = append(byPath[current], domain.LineRange{Start: start, End: start + count - 1})
		}
	}
	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	files := make([]domain.FileDiff, 0, len(paths))
	for _, path := range paths {
		files = append(files, domain.FileDiff{Path: path, AddedRanges: byPath[path]})
	}
	return files, nil
}

func Intersects(issue domain.Issue, files []domain.FileDiff) bool {
	if issue.Line == nil {
		return false
	}
	for _, file := range files {
		if file.Path != issue.Path {
			continue
		}
		for _, lineRange := range file.AddedRanges {
			if *issue.Line >= lineRange.Start && *issue.Line <= lineRange.End {
				return true
			}
		}
	}
	return false
}

func DebugDiff(result domain.DiffResult) string {
	return fmt.Sprintf("%d files, +%d -%d", result.Summary.FilesChanged, result.Summary.AddedLines, result.Summary.DeletedLines)
}
