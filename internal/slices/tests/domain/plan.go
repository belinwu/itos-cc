package domain

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// TestRef is a unit test a plan names: Name "" is the whole package.
type TestRef struct {
	Package string
	Name    string
}

// Mentions is what a line of a Done when section names, as the language
// reads its commands: the scenario IDs and unit tests they run, and how many
// commands it saw that name tests it could not read.
type Mentions struct {
	IDs    []string
	Tests  []TestRef
	Unread int
}

// Trailer is a commit's trailer, as git's trailer block holds it.
type Trailer struct {
	Key   string
	Value string
}

// Commit is a commit of the range a plan reads, with its trailers.
type Commit struct {
	SHA      string
	Trailers []Trailer
}

// ErrFrom is a FROM no commit git can read, and ErrTo a TO none; ErrNoRepository
// is a project that is in no git repository.
var (
	ErrFrom         = errors.New("FROM is no commit git can read")
	ErrTo           = errors.New("TO is no commit git can read")
	ErrNoRepository = errors.New("the project is in no git repository")
)

// History is the project's commits, as the plan reads them.
type History interface {
	// Commits are the commits of FROM..TO, the oldest first, with their
	// trailers: ErrFrom or ErrTo when a rev names no commit, ErrNoRepository
	// when there is no repository to ask.
	Commits(ctx context.Context, from, to string) ([]Commit, error)
}

// Issue is an issue body the workflow fetched, by the name it was given.
type Issue struct {
	File string
	Text string
}

// PlanInput is what a plan is made from.
type PlanInput struct {
	// Full plans the whole suite.
	Full bool
	// FromReason, when not empty, says why FROM could not be read: the plan
	// is the full suite.
	FromReason string
	Language   Language
	// Template is the scenario command's template, the language's default
	// when it is empty.
	Template string
	// Suite is the package the language's scenarios run from, which a full
	// plan leaves out of its unit jobs when there are scenarios.
	Suite string
	// SmokeTag is the tag that puts a live scenario in the smoke set.
	SmokeTag string
	Features []Feature
	Packages []Package
	Commits  []Commit
	Issues   []Issue
	Timings  Timings
	Shards   int
}

// ScenarioItem is a scenario a plan runs, where it is and what named it.
type ScenarioItem struct {
	ID      string   `json:"id"`
	File    string   `json:"file"`
	Sources []string `json:"sources"`
}

// TestItem is a unit test a plan runs: Name "" is the whole package.
type TestItem struct {
	Package string   `json:"package"`
	Name    string   `json:"name"`
	Sources []string `json:"sources"`
}

// Shard is a job's place among the jobs of its kind.
type Shard struct {
	Index int `json:"index"`
	Of    int `json:"of"`
}

// Job is a command the workflow runs, with what it runs.
type Job struct {
	Name      string         `json:"name"`
	Language  string         `json:"language"`
	Kind      string         `json:"kind"`
	Shard     Shard          `json:"shard"`
	Scenarios []ScenarioItem `json:"scenarios,omitempty"`
	Tests     []TestItem     `json:"tests,omitempty"`
	Command   string         `json:"command"`
	Report    string         `json:"report,omitempty"`
}

// Plan is the tests a change runs.
type Plan struct {
	Full    bool     `json:"full"`
	Reasons []string `json:"reasons"`
	Jobs    []Job    `json:"jobs"`
}

var idPattern = regexp.MustCompile(`\bID-[A-Za-z0-9]+-[0-9]+\b`)

// IDsIn are the scenario IDs a text names, each with its @, in order, once.
func IDsIn(text string) []string {
	var ids []string
	for _, id := range idPattern.FindAllString(text, -1) {
		if id = Tag(id); !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// collector gathers what a plan runs, with the sources that named each.
type collector struct {
	live      map[string]string
	scenarios map[string][]string
	smoked    map[string]bool
	whole     map[string][]string
	tests     map[TestRef][]string
	reasons   []string
}

func (c *collector) reason(format string, args ...any) {
	if text := fmt.Sprintf(format, args...); !slices.Contains(c.reasons, text) {
		c.reasons = append(c.reasons, text)
	}
}

func add(sources []string, source string) []string {
	if slices.Contains(sources, source) {
		return sources
	}
	return append(sources, source)
}

func (c *collector) scenario(id, source string) {
	c.scenarios[id] = add(c.scenarios[id], source)
}

func (c *collector) test(t TestRef, source string) {
	if t.Name == "" {
		c.whole[t.Package] = add(c.whole[t.Package], source)
		return
	}
	c.tests[t] = add(c.tests[t], source)
}

// named adds the IDs a source names, each a reason for the full suite when
// it is no live scenario.
func (c *collector) named(ids []string, source, where string) {
	for _, id := range ids {
		if _, ok := c.live[id]; !ok {
			c.reason("%s: %s is no live scenario", where, id)
			continue
		}
		c.scenario(id, source)
	}
}

// MakePlan is the tests the input's change runs: the smoke set and what the
// commits' trailers and the issues' Done when sections name, the whole suite
// when the input says so or when something they name cannot be read.
func MakePlan(in PlanInput) Plan {
	c := &collector{live: map[string]string{}, scenarios: map[string][]string{}, smoked: map[string]bool{}, whole: map[string][]string{}, tests: map[TestRef][]string{}}
	for _, f := range in.Features {
		for _, s := range f.Scenarios {
			if s.Live && s.ID != "" {
				c.live[s.ID] = f.File
			}
		}
	}
	full := in.Full
	if in.FromReason != "" {
		full = true
		c.reason("%s", in.FromReason)
	}
	if !full {
		c.smoke(in)
		c.trailers(in)
		c.issues(in)
		full = len(c.reasons) > 0
	}
	if full {
		c.everything(in)
	}
	plan := Plan{Full: full, Reasons: []string{}, Jobs: []Job{}}
	if full && !in.Full {
		plan.Reasons = c.reasons
	}
	plan.Jobs = c.jobs(in)
	return plan
}

// smoke adds the smoke set: every live scenario carrying the smoke tag and
// every unit test the language marks.
func (c *collector) smoke(in PlanInput) {
	for _, f := range in.Features {
		for _, s := range f.Scenarios {
			if s.Live && s.ID != "" && s.Has(in.SmokeTag) {
				c.scenario(s.ID, "smoke")
				c.smoked[s.ID] = true
			}
		}
	}
	for _, p := range in.Packages {
		for _, name := range p.Smoke {
			c.test(TestRef{Package: p.Name, Name: name}, "smoke")
		}
	}
}

func (c *collector) trailers(in PlanInput) {
	for _, commit := range in.Commits {
		source := "trailer " + commit.SHA[:min(8, len(commit.SHA))]
		where := "commit " + source[len("trailer "):]
		for _, t := range commit.Trailers {
			switch strings.ToLower(t.Key) {
			case "scenarios":
				for _, token := range strings.FieldsFunc(t.Value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
					if ids := IDsIn(token); len(ids) == 1 && Tag(token) == ids[0] {
						c.named(ids, source, where)
						continue
					}
					c.reason("%s: Scenarios names %q, which is no scenario ID", where, token)
				}
			case "test":
				if ref, ok := in.Language.Test(t.Value); ok {
					c.test(ref, source)
				} else {
					c.reason("%s: Test trailer %q is not a package and a test name", where, t.Value)
				}
			}
		}
	}
}

func (c *collector) issues(in PlanInput) {
	for _, issue := range in.Issues {
		source := "issue " + issue.File
		for _, line := range DoneWhen(issue.Text) {
			c.named(IDsIn(line), source, issue.File)
			m := in.Language.Read(line)
			c.named(m.IDs, source, issue.File)
			for _, t := range m.Tests {
				c.test(t, source)
			}
			if m.Unread > 0 {
				c.reason("%s: Done when line %q names %d test commands it cannot read", issue.File, strings.TrimSpace(line), m.Unread)
			}
		}
	}
}

// everything is every live scenario and every package, whole.
func (c *collector) everything(in PlanInput) {
	c.scenarios, c.smoked, c.whole, c.tests = map[string][]string{}, map[string]bool{}, map[string][]string{}, map[TestRef][]string{}
	for id := range c.live {
		c.scenarios[id] = []string{}
	}
	for _, p := range in.Packages {
		if len(p.Tests) == 0 || (in.Suite != "" && p.Name == in.Suite && len(c.live) > 0) {
			continue
		}
		c.whole[p.Name] = []string{}
	}
}

func (c *collector) jobs(in PlanInput) []Job {
	n := max(in.Shards, 1)
	var jobs []Job
	scenarios := slices.Sorted(maps2keys(c.scenarios))
	template := in.Template
	if template == "" {
		template = in.Language.ScenarioTemplate()
	}
	// The smoke scenarios run by their tag, so they all belong to the first
	// job; the others are sharded by what they name.
	var named, smoked []string
	for _, id := range scenarios {
		if c.smoked[id] {
			smoked = append(smoked, id)
		} else {
			named = append(named, id)
		}
	}
	groups := balance(named, scenarioWeights(named, in.Timings), n, preload(smoked, in.Timings))
	if len(groups) > 0 {
		groups[0] = append(groups[0], smoked...)
	}
	for i, group := range groups {
		if len(group) == 0 {
			continue
		}
		job := Job{Name: fmt.Sprintf("%s-scenarios-%d", in.Language.Key(), i+1), Language: in.Language.Key(), Kind: "scenarios", Shard: Shard{Index: i + 1, Of: n}}
		slices.Sort(group)
		var tags []string
		for _, id := range group {
			job.Scenarios = append(job.Scenarios, ScenarioItem{ID: id, File: c.live[id], Sources: c.scenarios[id]})
			if !c.smoked[id] {
				tags = append(tags, id)
			}
		}
		if len(smoked) > 0 && i == 0 {
			tags = append([]string{Tag(in.SmokeTag)}, tags...)
		}
		job.Report = job.Name + ".cucumber.json"
		job.Command = in.Language.Scenarios(template, tags, group, job.Report)
		jobs = append(jobs, job)
	}
	packages := map[string]bool{}
	for p := range c.whole {
		packages[p] = true
	}
	for t := range c.tests {
		packages[t.Package] = true
	}
	names := slices.Sorted(maps2keys(packages))
	unitWeights := unitWeights(names, c, in.Timings)
	for i, group := range balance(names, unitWeights, n, 0) {
		if len(group) == 0 {
			continue
		}
		job := Job{Name: fmt.Sprintf("%s-unit-%d", in.Language.Key(), i+1), Language: in.Language.Key(), Kind: "unit", Shard: Shard{Index: i + 1, Of: n}}
		slices.Sort(group)
		var refs []TestRef
		for _, p := range group {
			if sources, whole := c.whole[p]; whole {
				job.Tests = append(job.Tests, TestItem{Package: p, Sources: unionSources(sources, c.testSources(p))})
				refs = append(refs, TestRef{Package: p})
				continue
			}
			for _, t := range c.testsOf(p) {
				job.Tests = append(job.Tests, TestItem{Package: p, Name: t.Name, Sources: c.tests[t]})
				refs = append(refs, t)
			}
		}
		job.Command = in.Language.Unit(refs)
		jobs = append(jobs, job)
	}
	return jobs
}

func (c *collector) testsOf(pkg string) []TestRef {
	var refs []TestRef
	for t := range c.tests {
		if t.Package == pkg {
			refs = append(refs, t)
		}
	}
	slices.SortFunc(refs, func(a, b TestRef) int { return strings.Compare(a.Name, b.Name) })
	return refs
}

func (c *collector) testSources(pkg string) []string {
	var sources []string
	for _, t := range c.testsOf(pkg) {
		sources = unionSources(sources, c.tests[t])
	}
	return sources
}

func unionSources(a, b []string) []string {
	out := append([]string{}, a...)
	for _, s := range b {
		out = add(out, s)
	}
	return out
}

func maps2keys[V any](m map[string]V) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// weight is a test's time, known or not.
type weight struct {
	seconds float64
	known   bool
}

func scenarioWeights(ids []string, t Timings) map[string]float64 {
	raw := map[string]weight{}
	for _, id := range ids {
		s, ok := t.Go.Scenarios[id]
		raw[id] = weight{s, ok}
	}
	return resolve(raw)
}

func unitWeights(packages []string, c *collector, t Timings) map[string]float64 {
	raw := map[string]weight{}
	for _, p := range packages {
		if _, whole := c.whole[p]; whole {
			s, ok := t.Go.Packages[p]
			raw[p] = weight{s, ok}
			continue
		}
		var sum float64
		known := true
		for _, ref := range c.testsOf(p) {
			s, ok := t.Go.Unit[ref.Package+" "+ref.Name]
			sum += s
			known = known && ok
		}
		raw[p] = weight{sum, known}
	}
	return resolve(raw)
}

// preload is the time of the scenarios that run first, in the first job.
func preload(ids []string, t Timings) float64 {
	var sum float64
	for _, w := range scenarioWeights(ids, t) {
		sum += w
	}
	return sum
}

// resolve gives each unknown weight the median of the known ones, and every
// test 1 when none is known, so the shards balance by count.
func resolve(raw map[string]weight) map[string]float64 {
	var known []float64
	for _, w := range raw {
		if w.known {
			known = append(known, w.seconds)
		}
	}
	median := 1.0
	if len(known) > 0 {
		sort.Float64s(known)
		median = known[len(known)/2]
		if len(known)%2 == 0 {
			median = (known[len(known)/2-1] + known[len(known)/2]) / 2
		}
	}
	out := map[string]float64{}
	for k, w := range raw {
		out[k] = median
		if w.known {
			out[k] = w.seconds
		}
	}
	return out
}

// balance splits items into n groups, longest first onto the lightest group,
// the lowest numbered when they tie.
func balance(items []string, weights map[string]float64, n int, first float64) [][]string {
	order := slices.Clone(items)
	slices.SortStableFunc(order, func(a, b string) int {
		switch {
		case weights[a] > weights[b]:
			return -1
		case weights[a] < weights[b]:
			return 1
		}
		return strings.Compare(a, b)
	})
	groups := make([][]string, n)
	loads := make([]float64, n)
	loads[0] = first
	for _, item := range order {
		lightest := 0
		for i := range loads {
			if loads[i] < loads[lightest] {
				lightest = i
			}
		}
		groups[lightest] = append(groups[lightest], item)
		loads[lightest] += weights[item]
	}
	return groups
}
