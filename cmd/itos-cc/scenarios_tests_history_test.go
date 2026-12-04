package main

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	mutants "github.com/donvargax/itos-cc/internal/slices/mutation/domain"
	mutantstest "github.com/donvargax/itos-cc/internal/slices/mutation/domain/porttest"
	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/golang"
	testsdomain "github.com/donvargax/itos-cc/internal/slices/tests/domain"
	testsporttest "github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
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

// Diff is the files FROM..TO changed between the two commits' trees, with
// the lines of each file's new text that differ, as git diff -U0 gives them.
func (c memoryCommits) Diff(ctx context.Context, from, to string) ([]testsdomain.Change, error) {
	toID, failure := c.history.Resolve(ctx, to)
	if failure != nil {
		return nil, c.failed(failure, testsdomain.ErrTo)
	}
	fromID, failure := c.history.Resolve(ctx, from)
	if failure != nil {
		return nil, c.failed(failure, testsdomain.ErrFrom)
	}
	before, after := c.history.Repository.Commits[fromID].Files, c.history.Repository.Commits[toID].Files
	var changes []testsdomain.Change
	for _, name := range slices.Sorted(maps.Keys(mergedKeys(before, after))) {
		old, was := before[name]
		text, is := after[name]
		if was && is && old == text {
			continue
		}
		change := testsdomain.Change{Path: name, Deleted: !is, Hunks: lineHunks(old, text)}
		if ext := path.Ext(name); is && (ext == ".go" || ext == ".feature") {
			change.Text = []byte(text)
		}
		changes = append(changes, change)
	}
	return changes, nil
}

func mergedKeys(a, b map[string]string) map[string]bool {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	return keys
}

// lineHunks are the runs of lines of after that differ from before, found
// from their longest common subsequence, and the places lines were deleted.
func lineHunks(before, after string) []testsdomain.Hunk {
	a, b := strings.Split(strings.TrimSuffix(before, "\n"), "\n"), strings.Split(strings.TrimSuffix(after, "\n"), "\n")
	if before == "" {
		a = nil
	}
	if after == "" {
		b = nil
	}
	common := make([][]int, len(a)+1)
	for i := range common {
		common[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			common[i][j] = max(common[i+1][j], common[i][j+1])
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			}
		}
	}
	// A region is the lines that differ between two lines both files hold:
	// what it adds is a hunk of the new file, and when it only deletes, the
	// hunk is the place after the line before it.
	var hunks []testsdomain.Hunk
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		if i < len(a) && j < len(b) && a[i] == b[j] {
			i, j = i+1, j+1
			continue
		}
		start := j
		for i < len(a) || j < len(b) {
			if i < len(a) && j < len(b) && a[i] == b[j] {
				break
			}
			if j < len(b) && (i == len(a) || common[i][j+1] >= common[i+1][j]) {
				j++
			} else {
				i++
			}
		}
		hunks = append(hunks, testsdomain.Hunk{Start: start + 1, Count: j - start})
		if j == start {
			hunks[len(hunks)-1].Start = start
		}
	}
	return hunks
}

// goInMemory is Go whose importers are read from the project's files in
// memory, where go list could not run.
type goInMemory struct {
	golang.Language
	files testsporttest.Files
}

func (g goInMemory) Importers(context.Context) (map[string][]string, error) {
	module := ""
	for _, line := range strings.Split(g.files["go.mod"], "\n") {
		if rest, ok := strings.CutPrefix(line, "module "); ok {
			module = strings.TrimSpace(rest)
		}
	}
	importers := map[string][]string{}
	for name, text := range g.files {
		if path.Ext(name) != ".go" {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, text, parser.ImportsOnly)
		if err != nil {
			return nil, err
		}
		importer := "."
		if dir := path.Dir(name); dir != "." {
			importer = "./" + dir
		}
		for _, spec := range file.Imports {
			imported, _ := strconv.Unquote(spec.Path.Value)
			if rest, ok := strings.CutPrefix(imported, module+"/"); ok && !slices.Contains(importers["./"+rest], importer) {
				importers["./"+rest] = append(importers["./"+rest], importer)
			}
		}
	}
	return importers, nil
}
