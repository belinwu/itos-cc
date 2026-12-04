// Package git is the tests slice's History adapter: the commits of a range
// read with git, in the folder the tests command runs in.
package git

import (
	"context"
	"errors"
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
