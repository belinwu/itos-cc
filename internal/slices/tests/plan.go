package tests

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Plan is tests plan's command line: the range, or all, the issues, the
// shards and the timings.
type Plan struct {
	Range    []string `arg:"" optional:"" name:"FROM TO" help:"the commits of the change: FROM..TO, whose trailers name tests; a FROM git cannot read plans the full suite"`
	Full     bool     `name:"full" help:"plan the whole suite, every live scenario and every package"`
	Issue    []string `name:"issue" sep:"none" placeholder:"FILE" help:"an issue body in Markdown, whose Done when section names tests (repeat for each issue)"`
	Shards   int      `placeholder:"N" default:"1" help:"split each kind of job into N jobs, balanced by the timings"`
	Timings  string   `placeholder:"FILE" help:"the timings file tests report writes, to balance the shards; one that is not there balances by count"`
	Features string   `placeholder:"DIR" default:"features" help:"the folder of the feature files, from the project root"`
	SmokeTag string   `name:"smoke-tag" placeholder:"TAG" default:"@smoke" help:"the tag of the scenarios that are the smoke set"`
	JSON     bool     `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what the plan's help says beyond its flags.
func (Plan) Contract() cli.Contract {
	return cli.Contract{
		About: `
Plans the tests a change runs, so a project's CI keeps no planner script: the
smoke set, and the tests the range FROM..TO names in three places.

  - the commits' trailers: Scenarios: ID-CART-01, @ID-CART-02 (IDs with or
    without @, separated by commas or spaces, the trailer repeating) and, in
    Go, Test: ./internal/billing TestInvoiceTotal;
  - each --issue file's Done when section, from a heading named so (any level
    and case) or a line starting Done when:, up to the next heading: scenario
    IDs, and go test commands, read with a shell parser, inside env, sh -c and
    sh -ec, after ;, && and ||, and commas, inside $(...) and with
    redirections. A package with -run gives unit tests, a package alone the
    whole package, and ./features with -godog.tags or -scenarios scenario IDs;
  - the smoke set: every live scenario tagged @smoke (--smoke-tag) and every Go
    test whose doc comment holds the line //itoscc:smoke. No file lists it.

The plan is the full suite, with a reason for each cause, when FROM is no
commit git can read (a new branch's all-zero SHA, a rev outside the clone), a
trailer or Done when line names a test the plan cannot read, or an ID is no
live scenario. A TO git cannot read is an error. --full plans the whole suite
at once.

--shards N splits each kind of job into N jobs, balanced by --timings, longest
first, unknown tests at the median, or by count without it; scenarios are
sharded by scenario, unit tests by package. With --full, a package whose timings
hold per-test times is split by top-level test (a subtest stays with its test):
each timed test is its own unit, and the package's untimed tests are one
catch-all, go test ./pkg -skip '^(TestA|TestB)$', weighted at the median. Each
job's command is one shell
line, run with bash -c. Chained unit commands take go test's flags through
GOFLAGS. A scenario job writes its Cucumber report to the job's report file;
the command comes from a template, which itos-cc.yaml can set:

  tests:
    go:
      scenarios: go test ./features -godog.tags={tags} -godog.format=cucumber:{report}

{tags} is the shell-quoted, comma-joined godog tags, the smoke tag and the named
@IDs ('@smoke,@ID-CART-07'; with --full the shard's own @IDs), {ids} the IDs
without @ and separated by spaces, {report} the job's report file. Without --json, each job
is a line, its name and its command, then the reasons.`,
		JSON: `"full": whether the plan is the whole suite; "reasons": why it is, when it fell back;
   "jobs": each with "name" (<language>-<kind>-<n>), "language", "kind" (scenarios or unit),
   "shard" ({"index", "of"}), "scenarios" (id, file, sources) or "tests" (package, name, "" for
   the whole package or a catch-all, "except" the tests a catch-all leaves out, sources,
   "weight" in seconds), "weight" (the sum, in seconds), "command", and for scenarios "report"`,
		Rules: []string{
			"plan.args          the range and --full are given together or neither, or a flag is out of range",
			"plan.bad-rev       TO is no commit git can read: rev",
			"plan.no-git        the project is in no git repository, and the range needs one",
			"plan.unreadable    an --issue file is not there: file",
			"plan.no-language   the project is of no language a plan reads (Go: a go.mod at the root)",
			"timings.invalid    the timings file is not timings: file",
			"config.invalid     the tests key of itos-cc.yaml cannot be read: file",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "the plan was made, the full suite included"},
			{Code: cli.CodeUsage, Meaning: "a bad flag, a TO git cannot resolve, or an unreadable issue, timings or itos-cc.yaml file"},
			{Code: cli.CodeEnvironment, Meaning: "the project is in no git repository"},
		},
		Examples: []string{
			"itos-cc tests plan --full --shards 4 --timings .ci/timings.json --json",
			"itos-cc tests plan origin/main HEAD --issue issue-12.md --json",
		},
	}
}

// PlanQuery is what the plan asks.
type PlanQuery struct {
	From, To string
	Full     bool
	Issues   []string
	Shards   int
	Timings  string
	Features string
	SmokeTag string
}

// ErrBadQuery is a query no plan answers: its words are the problem's.
var ErrBadQuery = errors.New("plan.args")

// IssueError is an issue file the plan could not read.
type IssueError struct{ File string }

func (e *IssueError) Error() string { return e.File + " is not there" }

// ErrNoLanguage is a project of no language the plan reads.
var ErrNoLanguage = errors.New("no language")

// Plan makes the plan q asks, through the handler's ports.
func (h Handler) Plan(ctx context.Context, q PlanQuery) (domain.Plan, error) {
	project, err := domain.ReadProject(ctx, h.Files, h.Languages, q.Features)
	if err != nil {
		return domain.Plan{}, err
	}
	var language domain.Language
	for _, l := range h.Languages {
		if l.Name() == project.Language {
			language = l
		}
	}
	if language == nil {
		return domain.Plan{}, ErrNoLanguage
	}
	in := domain.PlanInput{Full: q.Full, Language: language, Suite: language.Suite(), SmokeTag: q.SmokeTag, Features: project.Features, Packages: project.Packages, Shards: q.Shards}
	text, _, err := h.Files.Read(ctx, domain.ConfigFile)
	if err != nil {
		return domain.Plan{}, err
	}
	config, err := domain.ParseConfig(text)
	if err != nil {
		return domain.Plan{}, err
	}
	in.Template = config.Scenarios[language.Key()]
	if q.Timings != "" {
		text, _, err := h.Files.Read(ctx, q.Timings)
		if err != nil {
			return domain.Plan{}, err
		}
		if in.Timings, err = domain.ParseTimings(text); err != nil {
			return domain.Plan{}, err
		}
	} else {
		in.Timings, _ = domain.ParseTimings(nil)
	}
	if !q.Full {
		commits, err := h.History.Commits(ctx, q.From, q.To)
		switch {
		case errors.Is(err, domain.ErrFrom):
			in.FromReason = fmt.Sprintf("%s is no commit git can read", q.From)
		case err != nil:
			return domain.Plan{}, err
		}
		in.Commits = commits
		for _, file := range q.Issues {
			body, found, err := h.Files.Read(ctx, file)
			if err != nil {
				return domain.Plan{}, err
			}
			if !found {
				return domain.Plan{}, &IssueError{File: file}
			}
			in.Issues = append(in.Issues, domain.Issue{File: file, Text: string(body)})
		}
	}
	return domain.MakePlan(in), nil
}

// Run makes the plan the command line names, through h and with the context
// cmd made, and returns the exit code the UI gives what it found.
func (c Plan) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	q := PlanQuery{Full: c.Full, Issues: c.Issue, Shards: c.Shards, Timings: c.Timings, Features: c.Features, SmokeTag: c.SmokeTag}
	switch {
	case c.Full && len(c.Range) > 0, !c.Full && len(c.Range) != 2, c.Shards < 1:
		return ui.Emit(c.JSON, domain.Plan{}, []*cli.Problem{cli.NewProblem(cli.CodeUsage, "plan.args",
			"tests plan takes FROM and TO, or --full alone, and --shards of at least 1",
			"Run 'itos-cc tests plan FROM TO', or 'itos-cc tests plan --full', with --shards N of 1 or more.")})
	}
	if !c.Full {
		q.From, q.To = c.Range[0], c.Range[1]
	}
	plan, err := h.Plan(ctx, q)
	if err != nil {
		if p := problemOfPlan(err, q); p != nil {
			return ui.Emit(c.JSON, domain.Plan{}, []*cli.Problem{p})
		}
		return ui.Emit(c.JSON, domain.Plan{}, ui.Problems(err))
	}
	if !c.JSON {
		for _, job := range plan.Jobs {
			_, _ = fmt.Fprintf(ui.Stdout, "%s: %s\n", job.Name, job.Command)
		}
		for _, reason := range plan.Reasons {
			_, _ = fmt.Fprintf(ui.Stdout, "full suite: %s\n", reason)
		}
		if len(plan.Jobs) == 0 {
			_, _ = fmt.Fprintln(ui.Stdout, "nothing to run")
		}
		return ui.Emit(false, nil, nil)
	}
	return ui.Emit(true, plan, nil)
}

// problemOfPlan words a failure of making a plan as a problem a person
// reads, nil for what is none of its own, which the UI words.
func problemOfPlan(err error, q PlanQuery) *cli.Problem {
	var issue *IssueError
	switch {
	case errors.Is(err, domain.ErrTimings):
		return cli.NewProblem(cli.CodeUsage, "timings.invalid", fmt.Sprintf("%s is not a timings file: %v", q.Timings, err),
			"Write it with 'itos-cc tests report --timings FILE', or remove it to balance by count.").With("file", q.Timings)
	case errors.Is(err, domain.ErrConfig):
		return cli.NewProblem(cli.CodeUsage, "config.invalid", fmt.Sprintf("%s: %s", domain.ConfigFile, strings.TrimPrefix(err.Error(), domain.ErrConfig.Error()+": ")),
			"Set tests.<language>.scenarios to a command with the placeholders {tags}, {ids} and {report}.").With("file", domain.ConfigFile)
	case errors.Is(err, domain.ErrTo):
		return cli.NewProblem(cli.CodeUsage, "plan.bad-rev", fmt.Sprintf("%s is no commit git can read", q.To),
			"Name a commit that exists in this clone as TO.").With("rev", q.To)
	case errors.Is(err, domain.ErrNoRepository):
		return cli.NewProblem(cli.CodeEnvironment, "plan.no-git", "the project is in no git repository, and a range needs one",
			"Run it in a clone, or plan the full suite with --full.")
	case errors.As(err, &issue):
		return cli.NewProblem(cli.CodeUsage, "plan.unreadable", fmt.Sprintf("%s is not there", issue.File),
			"Fetch the issue's body into the file first, for each --issue.").With("file", issue.File)
	case errors.Is(err, ErrNoLanguage):
		return cli.NewProblem(cli.CodeUsage, "plan.no-language", "the project is of no language the plan reads",
			"Run it in a Go project, with a go.mod at its root.")
	}
	return nil
}
