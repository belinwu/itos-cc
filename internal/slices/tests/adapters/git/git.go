// Package git is the tests slice's History adapter: the commits of a range
// read with git, in the folder the tests command runs in.
package git

import (
	"context"
	"errors"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/donvargax/itos-cc/internal/project"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// History is the repository of Dir, the working directory when it is empty.
type History struct{ Dir string }

var _ domain.History = History{}

// Commits are the commits of FROM..TO, the oldest first, each with the
// trailers git reads from its message.
func (h History) Commits(ctx context.Context, from, to string) ([]domain.Commit, error) {
	dir := h.Dir
	if dir == "" {
		dir = "."
	}
	toSHA, err := project.ResolveAt(ctx, dir, to)
	var noGit *project.NoGitError
	switch {
	case errors.As(err, &noGit):
		return nil, errors.Join(domain.ErrNoRepository, err)
	case errors.Is(err, project.ErrBadRef):
		return nil, domain.ErrTo
	case err != nil:
		return nil, err
	}
	fromSHA, err := project.ResolveAt(ctx, dir, from)
	switch {
	case errors.Is(err, project.ErrBadRef):
		return nil, domain.ErrFrom
	case err != nil:
		return nil, err
	}
	out, err := project.GitIn(ctx, dir, "log", "--reverse", "--format=%H%x1f%B%x1e", fromSHA+".."+toSHA).Output()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	if err != nil {
		return nil, err
	}
	var commits []domain.Commit
	for _, record := range strings.Split(string(out), "\x1e") {
		sha, message, ok := strings.Cut(strings.TrimLeft(record, "\n"), "\x1f")
		if ok {
			commits = append(commits, domain.Commit{SHA: sha, Trailers: domain.ParseTrailers(message)})
		}
	}
	return commits, nil
}

var hunkHeader = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// Diff is the files FROM..TO changed, from git diff -U0, by their paths from
// Dir, each Go file and feature file with its text in TO.
func (h History) Diff(ctx context.Context, from, to string) ([]domain.Change, error) {
	dir := h.Dir
	if dir == "" {
		dir = "."
	}
	toSHA, err := project.ResolveAt(ctx, dir, to)
	var noGit *project.NoGitError
	switch {
	case errors.As(err, &noGit):
		return nil, errors.Join(domain.ErrNoRepository, err)
	case errors.Is(err, project.ErrBadRef):
		return nil, domain.ErrTo
	case err != nil:
		return nil, err
	}
	fromSHA, err := project.ResolveAt(ctx, dir, from)
	switch {
	case errors.Is(err, project.ErrBadRef):
		return nil, domain.ErrFrom
	case err != nil:
		return nil, err
	}
	out, err := project.GitIn(ctx, dir, "-c", "core.quotepath=off", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--relative", fromSHA, toSHA).Output()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	if err != nil {
		return nil, err
	}
	var changes []domain.Change
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			// With no renames both paths are one, so the line is
			// "a/<path> b/<path>".
			both := strings.TrimPrefix(line, "diff --git ")
			changes = append(changes, domain.Change{Path: strings.TrimPrefix(both[:(len(both)-1)/2], "a/")})
		case len(changes) == 0:
		case strings.HasPrefix(line, "deleted file mode"):
			changes[len(changes)-1].Deleted = true
		default:
			if m := hunkHeader.FindStringSubmatch(line); m != nil {
				start, _ := strconv.Atoi(m[1])
				count := 1
				if m[2] != "" {
					count, _ = strconv.Atoi(m[2])
				}
				last := &changes[len(changes)-1]
				last.Hunks = append(last.Hunks, domain.Hunk{Start: start, Count: count})
			}
		}
	}
	for i, c := range changes {
		if ext := path.Ext(c.Path); c.Deleted || (ext != ".go" && ext != ".feature") {
			continue
		}
		text, err := project.GitIn(ctx, dir, "show", toSHA+":./"+c.Path).Output()
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		if err != nil {
			return nil, err
		}
		changes[i].Text = text
	}
	return changes, nil
}
