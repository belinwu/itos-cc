package main

import (
	"context"
	"errors"
	"slices"

	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
	mutantstest "github.com/donvargax/itos-cc/internal/slices/mutation/domain/porttest"
	testsdomain "github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// memoryCommits is the tests command's History over the in-process driver's
// fixture repository: the commits of FROM..TO along first parents, each with
// the trailers of the message the fixture's git commit was given.
type memoryCommits struct{ history mutantstest.History }

var _ testsdomain.History = memoryCommits{}

func (c memoryCommits) Commits(ctx context.Context, from, to string) ([]testsdomain.Commit, error) {
	toID, failure := c.history.Resolve(ctx, to)
	if failure != nil {
		return nil, c.failed(failure, testsdomain.ErrTo)
	}
	fromID, failure := c.history.Resolve(ctx, from)
	if failure != nil {
		return nil, c.failed(failure, testsdomain.ErrFrom)
	}
	known := map[string]bool{}
	for pending := []string{fromID}; len(pending) > 0; {
		id := pending[0]
		pending = pending[1:]
		if !known[id] {
			known[id] = true
			pending = append(pending, c.history.Repository.Commits[id].Parents...)
		}
	}
	var commits []testsdomain.Commit
	for id := toID; id != "" && !known[id]; {
		commit := c.history.Repository.Commits[id]
		commits = append(commits, testsdomain.Commit{SHA: id, Trailers: testsdomain.ParseTrailers(commit.Message)})
		id = ""
		if len(commit.Parents) > 0 {
			id = commit.Parents[0]
		}
	}
	slices.Reverse(commits)
	return commits, nil
}

// failed is the port's error for a failure of the fixture's history, bad
// being the error of a rev it cannot resolve.
func (memoryCommits) failed(failure mutants.HistoryFailure, bad error) error {
	var none mutants.NoRepository
	if errors.As(failure, &none) {
		return errors.Join(testsdomain.ErrNoRepository, failure)
	}
	return bad
}
