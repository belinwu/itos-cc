package tests

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Check is tests smoke check's command line: the feature folder and the
// smoke file, and whether it prints lines or the one object a script reads.
type Check struct {
	Features string `placeholder:"DIR" default:"features" help:"the folder of the feature files, from the project root"`
	Smoke    string `placeholder:"FILE" help:"the smoke file, from the project root (default: smoke.yaml in the feature folder)"`
	JSON     bool   `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what the check's help says beyond its flags.
func (Check) Contract() cli.Contract {
	return cli.Contract{
		About: `
Holds the smoke file, features/smoke.yaml unless --smoke says otherwise, to
the project. Each entry names a feature file, from the feature folder, with
the live scenarios of it by ID and why each is the one, and more saying why
when it lists more than one; or a language's package, a ./ path in Go, with
its unit tests by name and why. It fails, naming each problem at once:

  - a feature file with a live scenario (an ID tag, not @wip) and no entry;
  - an ID that is no scenario of its file, or one that is not live;
  - an entry listing more than one scenario and saying no why in more;
  - an entry whose feature file, package or unit test is no longer there.

A project with no feature file needs an entry for every package with a unit
test. The language is the project's: Go when go.mod is at its root, its tests
found by parsing the _test.go files, never by running go. A smoke file that is
not there is an empty one.`,
		JSON: `"features", "scenarios", "unit_tests": how many feature files, scenarios and unit tests
   the smoke file lists`,
		Rules: []string{
			"smoke.unlisted      a feature file with a live scenario, or a package with a test, has no entry: file",
			"smoke.no-file       an entry names a feature file that is not there: file",
			"smoke.no-scenario   an ID is no scenario of its file: file, id",
			"smoke.not-live      an ID is a scenario tagged @wip: file, id",
			"smoke.more-missing  an entry lists more than one scenario and says no more: file",
			"smoke.no-package    an entry names a package with no unit tests: file",
			"smoke.no-test       an entry names a unit test its package has not: file, id",
			"smoke.invalid       the smoke file is not a list of entries: file",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the smoke file is complete, live and current"},
			{Code: cli.CodeNo, Meaning: "the smoke file has a problem"},
			{Code: cli.CodeUsage, Meaning: "the smoke file is not a list of entries"},
		},
		Examples: []string{
			"itos-cc tests smoke check",
			"itos-cc tests smoke check --features specs --smoke ci/smoke.yaml --json",
		},
	}
}

// CheckQuery is what the check asks: the feature folder and the smoke file.
type CheckQuery struct {
	Features string
	Smoke    string
}

// Check holds the smoke file q names to the project, through the handler's
// ports.
func (h Handler) Check(ctx context.Context, q CheckQuery) (domain.Report, error) {
	entries, project, err := domain.Gather(ctx, h.Files, h.Languages, q.Features, q.Smoke)
	if err != nil {
		return domain.Report{}, err
	}
	return domain.Check(entries, project), nil
}

// result is the object --json prints beside schema and ok.
type result struct {
	Features  int `json:"features"`
	Scenarios int `json:"scenarios"`
	UnitTests int `json:"unit_tests"`
}

// Run holds the smoke file the command line names, through h and with the
// context cmd made, and returns the exit code the UI gives what it found.
func (c Check) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	smoke := c.Smoke
	if smoke == "" {
		smoke = path.Join(c.Features, "smoke.yaml")
	}
	report, err := h.Check(ctx, CheckQuery{Features: c.Features, Smoke: smoke})
	if errors.Is(err, domain.ErrSmoke) {
		return ui.Emit(c.JSON, result{}, []*cli.Problem{
			cli.NewProblem(cli.CodeUsage, "smoke.invalid", fmt.Sprintf("%s is not a list of entries", smoke),
				"Write the smoke file as a YAML list: each entry a file with its scenarios, or a package with its tests.").With("file", smoke)})
	}
	if err != nil {
		return ui.Emit(c.JSON, result{}, ui.Problems(err))
	}
	out := result{Features: report.Files, Scenarios: report.Scenarios, UnitTests: report.UnitTests}
	var problems []*cli.Problem
	for _, f := range report.Findings {
		problems = append(problems, problemOf(f, smoke, report.Language))
	}
	if len(problems) == 0 && !c.JSON {
		_, _ = fmt.Fprintf(ui.Stdout, "smoke file complete: %s, %s, %s\n",
			count(out.Features, "feature file", "feature files"), count(out.Scenarios, "scenario", "scenarios"), count(out.UnitTests, "unit test", "unit tests"))
	}
	return ui.Emit(c.JSON, out, problems)
}

func count(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// problemOf words a finding as a problem a person reads, the smoke file
// being smoke, the language's name being language.
func problemOf(f domain.Finding, smoke, language string) *cli.Problem {
	var message, fix string
	switch f.Rule {
	case domain.Unlisted:
		if f.Package {
			message = fmt.Sprintf("%s has a Test function and no entry in the smoke file", f.Subject)
			fix = fmt.Sprintf("Add an entry for the package to %s, with one of its tests central to it and why.", smoke)
		} else {
			message = fmt.Sprintf("%s has live scenarios and no entry in the smoke file", f.Subject)
			fix = fmt.Sprintf("Add an entry for the file to %s, with one live scenario central to it and why.", smoke)
		}
	case domain.NoFile:
		message = fmt.Sprintf("%s is no feature file", f.Subject)
		fix = fmt.Sprintf("Remove its entry from %s, or name the feature file it moved to.", smoke)
	case domain.NoScenario:
		message = fmt.Sprintf("%s is no scenario of %s", f.ID, f.Subject)
		fix = fmt.Sprintf("Name a scenario the file has in %s, by its ID tag.", smoke)
	case domain.NotLive:
		message = fmt.Sprintf("%s of %s is not live", f.ID, f.Subject)
		fix = fmt.Sprintf("Name a live scenario of the file in %s, one not tagged @wip.", smoke)
	case domain.MoreMissing:
		message = fmt.Sprintf("%s lists more than one scenario and says no why in more", f.Subject)
		fix = fmt.Sprintf("Say in more why the entry lists several in %s, or keep one scenario.", smoke)
	case domain.NoPackage:
		name := "no tests"
		if language != "" {
			name = "no " + language + " tests"
		}
		message = fmt.Sprintf("%s has %s", f.Subject, name)
		fix = fmt.Sprintf("Remove its entry from %s, or name the package its tests moved to.", smoke)
	case domain.NoTest:
		message = fmt.Sprintf("%s is no test of %s", f.ID, f.Subject)
		fix = fmt.Sprintf("Name a test the package has in %s.", smoke)
	}
	p := cli.NewProblem(cli.CodeNo, f.Rule, message, fix).With("file", f.Subject)
	if f.ID != "" {
		p = p.With("id", f.ID)
	}
	return p
}
