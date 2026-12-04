package git_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/git"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.email=a@example.com", "-c", "user.name=a", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestCommitsAreTheRangeOldestFirstWithTheirTrailers(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: first")
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "feat: a\n\nScenarios: ID-A-1\nTest: ./a TestA")
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "fix: b\n\nbody")
	h := git.History{Dir: dir}
	commits, err := h.Commits(context.Background(), "HEAD~2", "HEAD")
	if err != nil || len(commits) != 2 {
		t.Fatalf("commits = %+v, %v", commits, err)
	}
	if want := []domain.Trailer{{Key: "Scenarios", Value: "ID-A-1"}, {Key: "Test", Value: "./a TestA"}}; len(commits[0].Trailers) != 2 || commits[0].Trailers[0] != want[0] || commits[0].Trailers[1] != want[1] {
		t.Errorf("trailers = %+v", commits[0].Trailers)
	}
	if len(commits[1].Trailers) != 0 || len(commits[0].SHA) != 40 {
		t.Errorf("commits = %+v", commits)
	}
	if none, err := h.Commits(context.Background(), "HEAD", "HEAD"); err != nil || len(none) != 0 {
		t.Errorf("an empty range = %+v, %v", none, err)
	}
}

func TestCommitsNameTheRevGitCannotRead(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	run(t, dir, "commit", "-q", "--allow-empty", "-m", "chore: first")
	h := git.History{Dir: dir}
	if _, err := h.Commits(context.Background(), "0000000000000000000000000000000000000000", "HEAD"); !errors.Is(err, domain.ErrFrom) {
		t.Errorf("an unreadable FROM = %v", err)
	}
	if _, err := h.Commits(context.Background(), "HEAD", "nope"); !errors.Is(err, domain.ErrTo) {
		t.Errorf("an unreadable TO = %v", err)
	}
	if _, err := h.Commits(context.Background(), "-x", "HEAD"); !errors.Is(err, domain.ErrFrom) {
		t.Errorf("a FROM that is a flag = %v", err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "f"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (git.History{Dir: outside}).Commits(context.Background(), "a", "b"); !errors.Is(err, domain.ErrNoRepository) {
		t.Errorf("outside a repository = %v", err)
	}
}

func TestDiffIsTheChangedLinesOfTheRangeWithTheTextOfGoAndFeatureFiles(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.go", "package a\n\nfunc A() {}\n\nfunc B() {}\n")
	write("gone.go", "package a\n")
	write("features/x y.feature", "Feature: X\n")
	write("notes.txt", "one\n")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "chore: first")
	write("a.go", "package a\n\nfunc A() { _ = 1 }\n\nfunc B() {}\n\nfunc C() {}\n")
	write("features/x y.feature", "Feature: X\n\n  Scenario: s\n")
	write("notes.txt", "two\n")
	write("new.go", "package a\n")
	if err := os.Remove(filepath.Join(dir, "gone.go")); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-q", "-m", "fix: second")
	changes, err := git.History{Dir: dir}.Diff(context.Background(), "HEAD~1", "HEAD")
	if err != nil || len(changes) != 5 {
		t.Fatalf("changes = %+v, %v", changes, err)
	}
	byPath := map[string]domain.Change{}
	for _, c := range changes {
		byPath[c.Path] = c
	}
	if c := byPath["a.go"]; len(c.Hunks) != 2 || c.Hunks[0] != (domain.Hunk{Start: 3, Count: 1}) || c.Hunks[1] != (domain.Hunk{Start: 6, Count: 2}) || !strings.Contains(string(c.Text), "func C()") {
		t.Errorf("a.go = %+v", c)
	}
	if c := byPath["gone.go"]; !c.Deleted || c.Text != nil || len(c.Hunks) != 1 || c.Hunks[0].Count != 0 {
		t.Errorf("gone.go = %+v", c)
	}
	if c := byPath["features/x y.feature"]; len(c.Hunks) != 1 || c.Hunks[0] != (domain.Hunk{Start: 2, Count: 2}) || c.Text == nil {
		t.Errorf("the feature file = %+v", c)
	}
	if c := byPath["notes.txt"]; c.Text != nil || len(c.Hunks) != 1 {
		t.Errorf("notes.txt = %+v", c)
	}
	if c := byPath["new.go"]; len(c.Hunks) != 1 || c.Hunks[0] != (domain.Hunk{Start: 1, Count: 1}) {
		t.Errorf("new.go = %+v", c)
	}
	same, err := git.History{Dir: dir}.Diff(context.Background(), "HEAD", "HEAD")
	if err != nil || len(same) != 0 {
		t.Errorf("an empty range = %+v, %v", same, err)
	}
	if _, err := (git.History{Dir: dir}).Diff(context.Background(), "nope", "HEAD"); !errors.Is(err, domain.ErrFrom) {
		t.Errorf("an unreadable FROM = %v", err)
	}
	if _, err := (git.History{Dir: dir}).Diff(context.Background(), "HEAD", "nope"); !errors.Is(err, domain.ErrTo) {
		t.Errorf("an unreadable TO = %v", err)
	}
}
