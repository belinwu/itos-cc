// Package dry is the dry command, a slice named for it: its kong struct and
// Run are the UI, and its Query and Handler the application.
//
// Run assembles the Query from the command line, the one copy of a command
// line's values, and hands it to Handle with the context cmd made. Handle
// only wires: the selection domain chooses the files through the Tree port
// it was given and parses each one, read through the same port and parsed
// by lang, asking the Surroundings port it was given what surrounds it, and
// the slice's own domain, its domain subpackage, finds the pairs and
// groups; the snapshot domain names each file from the project root, and
// its Store port records what was found. Run writes it, each file named
// from the working directory. The slice reads no file itself. A failure is
// the selection domain's or the snapshot domain's, which cmd's classifiers
// turn into problems, or lang's, an internal one; Run reports it through
// the UI. It has no classifier of its own.
//
// Command declares the command to cmd, which assembles it into its one
// model (ADR-0051), and Ports are the ports its handler is built over,
// which cmd's adapters satisfy.
package dry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/cli"
	langport "github.com/donvargax/itos-cc/internal/lang/port"
	"github.com/donvargax/itos-cc/internal/past"
	"github.com/donvargax/itos-cc/internal/selection"
	"github.com/donvargax/itos-cc/internal/selection/port"
	"github.com/donvargax/itos-cc/internal/slices/dry/domain"
	"github.com/donvargax/itos-cc/internal/snapshot"
	snapport "github.com/donvargax/itos-cc/internal/snapshot/port"
)

// Command is the dry command as cmd assembles it: its name, the line the
// top-level help lists it by, and a fresh command line for each parser.
var Command = cli.Declaration{
	Name: "dry",
	Help: "functions similar enough to be duplicates",
	New:  func() any { return &CLI{} },
}

// CLI is the dry command's command line: the files it selects, as every
// command selects them (cli.Selection, first), the similarity a pair must
// reach, the smallest functions it compares, and whether it prints lines or
// the one object a script reads. Its defaults are domain.Defaults, a
// test holds.
type CLI struct {
	cli.Selection
	cli.Past
	Threshold float64 `placeholder:"N" default:"0.82" help:"minimum similarity, 0–1"`
	MinLines  int     `name:"min-lines" placeholder:"N" default:"4" help:"skip functions shorter than N lines"`
	MinNodes  int     `name:"min-nodes" placeholder:"N" default:"20" help:"skip functions with fewer than N normalized syntax nodes"`
	JSON      bool    `name:"json" help:"print one JSON object on stdout instead of text (shape below)"`
}

// Contract is what dry's help says beyond its flags: what it finds, the
// --json object a script reads, and every exit code it can return. A
// scenario checks the help and a script reads it.
func (CLI) Contract() cli.Contract {
	return cli.Contract{
		About: `
Finds functions in the same language whose normalized structure is similar
enough to review as duplicates, grouping those linked by similar pairs.
Local names, field names, and literals do not count; called functions,
operators, and the shape of the code do.

It reads the project's .feature files beside the sources, those itos-cc.yaml's
exclude leaves in, and reports their step text, as advice only: step texts
that score at least --threshold, by the words they share, once quoted values,
numbers and <names> are written <_> (SIMILAR STEPS, each text with every
file:line that uses it, so they can be merged into one step), and three or
more consecutive steps repeated in two or more scenarios (REPEATED STEPS, a
candidate for a Background or one higher-level step), each run unless a run
one step longer, to its left or right, repeats in as many scenarios, and with
"background" true, and a note in the text, when every scenario of one feature
file starts with it. The same text used again is normal and never reported. A
feature file the Gherkin parser cannot read is the problem
dry.feature.unparsed, advisory: dry still exits 0. A project with no feature file prints
what it did before.

With paths or --changed, those files are compared against every source under
the working directory, so a change is checked against the whole project.
The sources itos-cc.yaml's exclude names are left out of both, however they
are chosen. Writes .metrics/dry.json.

With --at COMMIT the command measures that commit's tree, read from git's
objects, as if it were checked out: the working tree is never read, nothing
is written to .metrics/, and the commit's own itos-cc.yaml is the settings.
Each result is kept per commit in the git common directory, shared by every
worktree.`,
		JSON: `"threshold", "candidates": [{"score", "language", "left", "right"}],
   "groups": [{"language", "min_score", "max_score", "members": [{"file",
   "start_line", "end_line", "namespace", "name", "nodes"}]}], and, when the
   project has feature files, "steps": {"similar": [{"min_score",
   "max_score", "texts": [{"text", "uses": [{"file", "line", "text"}]}]}],
   "sequences": [{"steps": [text], "places": [{"file", "scenario",
   "start_line", "end_line"}], "background"}]}`,
		Rules: []string{
			"config.invalid  itos-cc.yaml cannot be read: file, and key for an exclude glob",
			"at.bad-rev      --at names no commit of the repository: rev",
			"at.no-git       --at outside a git repository",
			"flags.conflict  --at with --changed: flag",
			"dry.feature.unparsed  a feature file the Gherkin parser cannot read, reported with exit 0: file",
		},
		Exits: []cli.Exit{
			{Code: 0, Meaning: "success, duplicates or not"},
			{Code: cli.CodeUsage, Meaning: "a usage or config error: a bad flag, path or revision, or an itos-cc.yaml that cannot be read"},
			{Code: cli.CodeEnvironment, Meaning: "--changed or --at outside a git repository"},
		},
		Examples: []string{
			"itos-cc dry --at HEAD~10",
			"itos-cc dry",
			"itos-cc dry --changed --json",
		},
	}
}

// Query is what the dry command asks: the duplicates among the sources
// paths and changed select, with paths or changed checked against every
// source under the working directory, by opt.
type Query struct {
	Paths   []string
	Changed bool
	Options domain.Options
	// At names the commit whose tree is checked instead of the working
	// tree's; "" for the working tree.
	At string
}

// Handler is the dry command's application: the working tree it selects
// and reads files through, what surrounds those files, which lang asks
// about to parse them, the store its snapshot is recorded in, and Exclude,
// the sources the project's settings leave out. cmd gives each through
// Ports (NewHandler), choosing the adapters behind them and reading the
// settings. No value of a command line is read here.
type Handler struct {
	Tree         port.Tree
	Surroundings langport.Surroundings
	Store        snapport.Store
	Exclude      selection.Exclusion
	// Past opens the commit a query names with At, and Version is the
	// itos-cc that measures it, which a kept result is keyed by.
	Past    past.Source
	Version string
}

// Ports are what the dry command reaches the world through, which cmd's
// adapters give it: the working tree it selects and reads files through,
// what surrounds those files, the store its snapshot is recorded in, and
// the sources the project's settings exclude, which cmd reads under the
// context of the Run that asks for the handler and whose failure it words
// as a person reads it.
type Ports interface {
	SelectionTree() port.Tree
	LangSurroundings() langport.Surroundings
	SnapshotStore() snapport.Store
	SelectionExclusion(ctx context.Context) (selection.Exclusion, error)
	PastCommits() past.Source
	BuildVersion() string
}

// NewHandler is the handler over p's tree, surroundings and store, leaving
// out the sources p's settings exclude, read under ctx; their failure is
// returned as p gave it, never wrapped, so the problem cmd worded is the
// one the person reads.
func NewHandler(ctx context.Context, p Ports) (Handler, error) {
	exclude, err := p.SelectionExclusion(ctx)
	if err != nil {
		return Handler{}, err
	}
	return Handler{Tree: p.SelectionTree(), Surroundings: p.LangSurroundings(), Store: p.SnapshotStore(), Exclude: exclude, Past: p.PastCommits(), Version: p.BuildVersion()}, nil
}

// Found is what Handle found: the pairs at or above the threshold, best
// first, and the groups they link. NoSources is set when paths or changed
// selected no source to check, so nothing was compared or recorded.
// Excluded is the count of the sources the paths and changed chose that
// Exclude left out.
type Found struct {
	Candidates []domain.Candidate
	Groups     []domain.Group
	NoSources  bool
	Excluded   int
	// Steps is what the feature files' step text holds, nil when the
	// project has none.
	Steps *domain.Steps
}

// Handle finds the duplicates q asks for and records them in dry.json,
// passing ctx on to the domains, lang and the ports, the sources the
// handler's Exclude names left out of the files checked and of the whole
// project they are checked against alike. Each side names its file by its
// path as selected, and dry.json by its path from the project root
// (snapshot.Key). A failure to select or read stops it with nothing found;
// a failure to record what was found returns it beside the failure.
func (h Handler) Handle(ctx context.Context, q Query) (Found, error) {
	if q.At != "" {
		return h.handleAt(ctx, q)
	}
	features, err := h.featureFiles(ctx, q)
	if err != nil {
		return Found{}, err
	}
	chosen, err := h.selectSources(ctx, q, features)
	if err != nil {
		return Found{}, err
	}
	all := chosen.Sources
	focus := map[string]bool{}
	if len(q.Paths) > 0 || q.Changed {
		for _, f := range chosen.Sources {
			focus[f] = true
		}
		if len(focus) == 0 && len(features.focus) == 0 {
			return Found{NoSources: true, Excluded: chosen.Excluded}, nil
		}
		whole, err := selection.Select(ctx, h.Tree, nil, false, h.Exclude)
		if err != nil {
			return Found{}, err
		}
		all = union(whole.Sources, chosen.Sources)
	}
	root, failure := h.Store.Root(ctx)
	if failure != nil {
		return Found{}, failure
	}
	var forms []domain.Form
	keys := map[string]string{}
	for _, path := range all {
		f, err := selection.Parse(ctx, h.Tree, h.Surroundings, path)
		if err != nil {
			return Found{}, err
		}
		keys[path] = snapshot.Key(root, path)
		forms = append(forms, domain.Forms(f, path, q.Options)...)
		f.Close()
	}
	found := Found{Candidates: []domain.Candidate{}, Excluded: chosen.Excluded}
	// Only feature files changed: no source is compared.
	if len(all) > 0 && (len(focus) > 0 || (len(q.Paths) == 0 && !q.Changed)) {
		if c := domain.Compare(forms, focus, q.Options); c != nil {
			found.Candidates = c
		}
	}
	found.Groups = domain.Groups(found.Candidates)
	candidates, groups := renamed(found.Candidates, found.Groups, func(path string) string { return keys[path] })
	snap := recorded{Version: snapshot.Version, Threshold: q.Options.Threshold, Candidates: candidates, Groups: groups}
	if len(features.all) > 0 {
		steps, err := h.steps(ctx, features, q.Options.Threshold)
		if err != nil {
			return Found{}, err
		}
		found.Steps = &steps
		named := steps.Renamed(func(path string) string { return snapshot.Key(root, path) })
		snap.Steps = &named
	}
	if failure := h.Store.Write(ctx, "dry.json", snap); failure != nil {
		return found, failure
	}
	return found, nil
}

// selectSources chooses the sources of q's paths and changed, a fragment
// only a feature file's path contains taken as naming that file and no
// source, not as unmatched.
func (h Handler) selectSources(ctx context.Context, q Query, features featureSet) (selection.Files, error) {
	paths := q.Paths
	for {
		chosen, err := selection.Select(ctx, h.Tree, paths, q.Changed, h.Exclude)
		var unmatched *port.Unmatched
		if !errors.As(err, &unmatched) || !slices.ContainsFunc(features.all, func(f string) bool { return strings.Contains(filepath.ToSlash(f), unmatched.Fragment) }) {
			return chosen, err
		}
		paths = slices.DeleteFunc(slices.Clone(paths), func(p string) bool { return filepath.ToSlash(p) == unmatched.Fragment })
		if len(paths) == 0 && !q.Changed {
			return selection.Files{}, nil
		}
	}
}

// featureSet is the project's feature files, those Exclude leaves in, and,
// when paths or changed chose files, those among them chosen.
type featureSet struct {
	all, focus []string
}

// featureFiles finds the feature files of the project and those q chose,
// when its Tree finds feature files at all.
func (h Handler) featureFiles(ctx context.Context, q Query) (featureSet, error) {
	var set featureSet
	tree, ok := h.Tree.(port.Features)
	if !ok {
		return set, nil
	}
	keep := func(files []string) []string {
		var kept []string
		for _, f := range files {
			if !h.Exclude.Excludes(f) {
				kept = append(kept, f)
			}
		}
		return kept
	}
	all, failure := tree.Features(ctx, []string{"."})
	if failure != nil {
		return set, failure
	}
	set.all = keep(all)
	if len(q.Paths) == 0 && !q.Changed {
		return set, nil
	}
	var roots, fragments []string
	for _, p := range q.Paths {
		if h.Tree.Exists(ctx, p) {
			roots = append(roots, p)
		} else {
			fragments = append(fragments, filepath.ToSlash(p))
		}
	}
	if q.Changed {
		changed, failure := tree.ChangedFeatures(ctx)
		if failure != nil {
			return set, failure
		}
		roots = append(roots, changed...)
	}
	if len(roots) > 0 {
		chosen, failure := tree.Features(ctx, roots)
		if failure != nil {
			return set, failure
		}
		set.focus = keep(chosen)
	}
	for _, f := range set.all {
		if slices.ContainsFunc(fragments, func(fragment string) bool { return strings.Contains(filepath.ToSlash(f), fragment) }) && !slices.Contains(set.focus, f) {
			set.focus = append(set.focus, f)
		}
	}
	return set, nil
}

// steps reads the feature files and finds what their step text holds.
func (h Handler) steps(ctx context.Context, set featureSet, threshold float64) (domain.Steps, error) {
	var texts []domain.FeatureText
	for _, path := range set.all {
		text, failure := h.Tree.Read(ctx, path)
		if failure != nil {
			return domain.Steps{}, failure
		}
		texts = append(texts, domain.FeatureText{File: path, Text: text})
	}
	focus := map[string]bool{}
	for _, f := range set.focus {
		focus[f] = true
	}
	return domain.FindSteps(texts, focus, threshold), nil
}

// handleAt finds the duplicates of the commit q.At names, its tree read
// through the ports the commit gives, its own itos-cc.yaml leaving sources
// out and nothing recorded in .metrics/, or the ones an earlier run kept
// for the same question.
func (h Handler) handleAt(ctx context.Context, q Query) (Found, error) {
	commit, err := h.Past.Open(ctx, q.At)
	if err != nil {
		return Found{}, err
	}
	at := Handler{Tree: commit.Tree, Surroundings: commit.Surroundings, Store: commit.Store, Exclude: selection.Exclusion(commit.Settings)}
	q.At = ""
	return past.Kept(ctx, commit, Command.Name, commit.Key(q, h.Version),
		func() (Found, error) { return at.Handle(ctx, q) },
		func(f Found) ([]byte, error) {
			candidates, groups := renamed(f.Candidates, f.Groups, commit.Rel)
			return json.Marshal(keptFound{Candidates: candidates, Groups: groups, NoSources: f.NoSources, Excluded: f.Excluded, Steps: stepsRenamed(f.Steps, commit.Rel)})
		},
		func(data []byte) (Found, error) {
			var kept keptFound
			if err := json.Unmarshal(data, &kept); err != nil {
				return Found{}, err
			}
			candidates, groups := renamed(kept.Candidates, kept.Groups, commit.Abs)
			return Found{Candidates: candidates, Groups: groups, NoSources: kept.NoSources, Excluded: kept.Excluded, Steps: stepsRenamed(kept.Steps, commit.Abs)}, nil
		})
}

// keptFound is what a run keeps of a commit's duplicates: each side's file
// named from the project root, never from where this worktree is.
type keptFound struct {
	Candidates []domain.Candidate `json:"candidates"`
	Groups     []domain.Group     `json:"groups"`
	NoSources  bool               `json:"no_sources"`
	Excluded   int                `json:"excluded"`
	Steps      *domain.Steps      `json:"steps,omitempty"`
}

// recorded is dry.json: the format version, the threshold, and the pairs
// and groups with each file named from the project root.
type recorded struct {
	Version    int                `json:"version"`
	Threshold  float64            `json:"threshold"`
	Candidates []domain.Candidate `json:"candidates"`
	Groups     []domain.Group     `json:"groups"`
	Steps      *domain.Steps      `json:"steps,omitempty"`
}

// union merges sorted path lists without duplicates; paths named outside the
// working directory still take part.
func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range [][]string{a, b} {
		for _, p := range list {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// renamed is candidates and groups with each side's file named by name,
// from its path as selected: dry.json's key, from the project root, or the
// system's form --json prints, from the working directory.
func renamed(candidates []domain.Candidate, groups []domain.Group, name func(path string) string) ([]domain.Candidate, []domain.Group) {
	side := func(s domain.Side) domain.Side {
		s.File = name(s.File)
		return s
	}
	var cs []domain.Candidate
	if candidates != nil {
		cs = []domain.Candidate{}
	}
	for _, c := range candidates {
		c.Left, c.Right = side(c.Left), side(c.Right)
		cs = append(cs, c)
	}
	var gs []domain.Group
	if groups != nil {
		gs = []domain.Group{}
	}
	for _, g := range groups {
		members := make([]domain.Side, 0, len(g.Members))
		for _, m := range g.Members {
			members = append(members, side(m))
		}
		g.Members = members
		gs = append(gs, g)
	}
	return cs, gs
}

// stepsRenamed is steps with each file named by name; nil is nil.
func stepsRenamed(steps *domain.Steps, name func(path string) string) *domain.Steps {
	if steps == nil {
		return nil
	}
	renamed := steps.Renamed(name)
	return &renamed
}

// result is the object --json prints beside schema and ok: the threshold,
// the pairs and the groups, empty lists rather than none.
type result struct {
	Threshold  float64            `json:"threshold"`
	Candidates []domain.Candidate `json:"candidates"`
	Groups     []domain.Group     `json:"groups"`
	// Steps is present when the project has feature files.
	Steps *domain.Steps `json:"steps,omitempty"`
}

// Run finds the duplicates the command line asks for, through h and with
// the context cmd made, and prints each group, or the object, or reports
// the failure it met, with what was found before it in the object, and
// returns the exit code the UI gives it.
func (c CLI) Run(ctx context.Context, ui *cli.UI, h Handler) int {
	opt := domain.Options{Threshold: c.Threshold, MinLines: c.MinLines, MinNodes: c.MinNodes}
	out := result{Threshold: opt.Threshold, Candidates: []domain.Candidate{}, Groups: []domain.Group{}}
	if conflict := c.Conflict(c.Changed); conflict != nil {
		return ui.Emit(c.JSON, out, []*cli.Problem{conflict})
	}
	found, err := h.Handle(ctx, Query{Paths: c.Paths, Changed: c.Changed, Options: opt, At: c.At})
	candidates, groups := renamed(found.Candidates, found.Groups, func(path string) string { return ui.Show(path).System() })
	if candidates != nil {
		out.Candidates = candidates
	}
	if groups != nil {
		out.Groups = groups
	}
	out.Steps = stepsRenamed(found.Steps, func(path string) string { return ui.Show(path).System() })
	unparsed := unparsedProblems(out.Steps)
	if out.Steps != nil {
		out.Steps.Unparsed = nil
	}
	if err != nil {
		return ui.Emit(c.JSON, out, append(ui.Problems(err), unparsed...))
	}
	if found.Excluded > 0 {
		ui.Line(fmt.Sprintf("%d sources left out by exclude in itos-cc.yaml", found.Excluded))
	}
	if found.NoSources {
		ui.Line("no source files to check")
		return ui.Emit(c.JSON, out, unparsed)
	}
	if !c.JSON {
		for _, g := range found.Groups {
			score := fmt.Sprintf("%.2f", g.MaxScore)
			if g.MinScore != g.MaxScore {
				score = fmt.Sprintf("%.2f–%.2f", g.MinScore, g.MaxScore)
			}
			_, _ = fmt.Fprintf(ui.Stdout, "DUPLICATE score=%s %s\n", score, g.Language)
			for _, s := range g.Members {
				_, _ = fmt.Fprintf(ui.Stdout, "  %s:%d-%d  %s#%s\n", ui.Show(s.File), s.StartLine, s.EndLine, s.Namespace, s.Name)
			}
		}
		c.printSteps(ui, found.Steps)
	}
	return ui.Emit(c.JSON, out, unparsed)
}

// unparsedProblems are the feature files steps lists as unparsed, each an
// advisory dry.feature.unparsed: dry still exits 0.
func unparsedProblems(steps *domain.Steps) []*cli.Problem {
	if steps == nil {
		return nil
	}
	var problems []*cli.Problem
	for _, u := range steps.Unparsed {
		p := cli.NewProblem(cli.CodeNo, "dry.feature.unparsed", u.File+": the Gherkin parser cannot read it: "+u.Message,
			"Fix the feature file so its steps can be compared.").With("file", u.File)
		p.Advisory = true
		problems = append(problems, p)
	}
	return problems
}

// printSteps prints what the feature files' step text holds: each group of
// similar texts with every use, then each repeated sequence with its places.
func (CLI) printSteps(ui *cli.UI, steps *domain.Steps) {
	if steps == nil {
		return
	}
	for _, g := range steps.Similar {
		score := fmt.Sprintf("%.2f", g.MaxScore)
		if g.MinScore != g.MaxScore {
			score = fmt.Sprintf("%.2f–%.2f", g.MinScore, g.MaxScore)
		}
		_, _ = fmt.Fprintf(ui.Stdout, "SIMILAR STEPS score=%s\n", score)
		for _, t := range g.Texts {
			_, _ = fmt.Fprintf(ui.Stdout, "  %s\n", t.Text)
			for _, u := range t.Uses {
				_, _ = fmt.Fprintf(ui.Stdout, "    %s:%d\n", ui.Show(u.File), u.Line)
			}
		}
	}
	for _, q := range steps.Sequences {
		_, _ = fmt.Fprintf(ui.Stdout, "REPEATED STEPS %d steps in %d scenarios, a candidate for a Background or one step\n", len(q.Steps), len(q.Places))
		for _, t := range q.Steps {
			_, _ = fmt.Fprintf(ui.Stdout, "  %s\n", t)
		}
		for _, p := range q.Places {
			_, _ = fmt.Fprintf(ui.Stdout, "    %s:%d-%d\n", ui.Show(p.File), p.StartLine, p.EndLine)
		}
		if q.Background {
			_, _ = fmt.Fprintln(ui.Stdout, "  every scenario of one feature file starts with these steps: a Background candidate")
		}
	}
}
