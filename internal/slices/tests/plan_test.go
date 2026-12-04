package tests

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

type fakeLanguage struct{}

func (fakeLanguage) Name() string  { return "Fake" }
func (fakeLanguage) Key() string   { return "fake" }
func (fakeLanguage) Suite() string { return "./suite" }
func (fakeLanguage) Packages(context.Context, domain.Files) ([]domain.Package, bool, error) {
	return []domain.Package{{Name: "./a", Tests: []string{"TestA"}}}, true, nil
}
func (fakeLanguage) Test(string) (domain.TestRef, bool) { return domain.TestRef{}, false }
func (fakeLanguage) Impact(domain.Change) domain.Impact { return domain.Impact{} }
func (fakeLanguage) Importers(context.Context) (map[string][]string, error) {
	return nil, nil
}
func (fakeLanguage) Global(string) bool       { return false }
func (fakeLanguage) ScenarioTemplate() string { return "scenarios {tags} {report}" }
func (fakeLanguage) Scenarios(template string, _, _ []string, report string) string {
	return strings.ReplaceAll(template, "{report}", report)
}
func (fakeLanguage) Unit([]domain.UnitTest) string { return "unit" }

type history struct {
	commits []domain.Commit
	changes []domain.Change
	err     error
}

func (h history) Commits(context.Context, string, string) ([]domain.Commit, error) {
	return h.commits, h.err
}

func (h history) Diff(context.Context, string, string) ([]domain.Change, error) {
	return h.changes, h.err
}

func runPlan(t *testing.T, files domain.Files, languages []domain.Language, h domain.History, c Plan) (code int, stdout, stderr string) {
	t.Helper()
	handler, err := NewHandler(t.Context(), ports{files: files, languages: languages, history: h})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code = c.Run(t.Context(), &cli.UI{Stdout: &out, Stderr: &errOut}, handler)
	return code, out.String(), errOut.String()
}

var planFiles = porttest.Files{"features/cart.feature": cart}

func TestPlanPrintsEachJobAndEachReasonAsALine(t *testing.T) {
	languages := []domain.Language{fakeLanguage{}}
	code, stdout, stderr := runPlan(t, planFiles, languages, history{err: domain.ErrFrom}, Plan{Range: []string{"zero", "HEAD"}, Shards: 1, Features: "features"})
	want := "fake-scenarios-1: scenarios {tags} fake-scenarios-1.cucumber.json\nfake-unit-1: unit\nfull suite: zero is no commit git can read\n"
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	code, stdout, _ = runPlan(t, porttest.Files{}, languages, nil, Plan{Full: true, Shards: 1, Features: "features"})
	if code != 0 || stdout != "fake-unit-1: unit\n" {
		t.Errorf("code %d, stdout %q", code, stdout)
	}
}

func TestPlanSaysWhenThereIsNothingToRun(t *testing.T) {
	code, stdout, _ := runPlan(t, porttest.Files{}, []domain.Language{emptyLanguage{}}, history{}, Plan{Range: []string{"a", "b"}, Shards: 1, Features: "features"})
	if code != 0 || stdout != "nothing to run\n" {
		t.Errorf("code %d, stdout %q", code, stdout)
	}
}

type emptyLanguage struct{ fakeLanguage }

func (emptyLanguage) Packages(context.Context, domain.Files) ([]domain.Package, bool, error) {
	return nil, true, nil
}

func TestPlanWordsEachWayItFailsAsAProblemWithItsExit(t *testing.T) {
	languages := []domain.Language{fakeLanguage{}}
	base := Plan{Range: []string{"a", "b"}, Shards: 1, Features: "features", JSON: true}
	with := func(f func(*Plan)) Plan { c := base; f(&c); return c }
	cases := []struct {
		name      string
		files     domain.Files
		languages []domain.Language
		history   domain.History
		plan      Plan
		code      int
		rule      string
	}{
		{"no range", planFiles, languages, history{}, with(func(c *Plan) { c.Range = nil }), cli.CodeUsage, "plan.args"},
		{"both", planFiles, languages, history{}, with(func(c *Plan) { c.Full = true }), cli.CodeUsage, "plan.args"},
		{"no shards", planFiles, languages, history{}, with(func(c *Plan) { c.Shards = 0 }), cli.CodeUsage, "plan.args"},
		{"bad TO", planFiles, languages, history{err: domain.ErrTo}, base, cli.CodeUsage, "plan.bad-rev"},
		{"no repository", planFiles, languages, history{err: domain.ErrNoRepository}, base, cli.CodeEnvironment, "plan.no-git"},
		{"no language", planFiles, nil, history{}, base, cli.CodeUsage, "plan.no-language"},
		{"bad timings", porttest.Files{"t.json": "x"}, languages, history{}, with(func(c *Plan) { c.Timings = "t.json" }), cli.CodeUsage, "timings.invalid"},
		{"bad config", porttest.Files{"itos-cc.yaml": "tests: ["}, languages, history{}, base, cli.CodeUsage, "config.invalid"},
		{"a failed git", planFiles, languages, history{err: errors.New("boom")}, base, cli.CodeInternal, "boom"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, _ := runPlan(t, c.files, c.languages, c.history, c.plan)
			if code != c.code || !strings.Contains(stdout, c.rule) {
				t.Errorf("code %d, stdout %s", code, stdout)
			}
		})
	}
}

type unreadable struct{ domain.Files }

func (unreadable) Read(context.Context, string) ([]byte, bool, error) {
	return nil, false, errors.New("disk gone")
}

func TestPlanReportsAFailedPortAsInternal(t *testing.T) {
	code, _, stderr := runPlan(t, unreadable{planFiles}, []domain.Language{fakeLanguage{}}, history{}, Plan{Full: true, Shards: 1, Features: "features"})
	if code != cli.CodeInternal || !strings.Contains(stderr, "disk gone") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}
