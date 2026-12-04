package git_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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
