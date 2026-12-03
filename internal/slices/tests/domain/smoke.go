package domain

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Entry is one entry of the smoke file: a feature file with the scenarios
// of it CI runs in place of every one, or a language's package with its unit
// tests. More says why an entry lists more than one scenario.
type Entry struct {
	File      string          `yaml:"file"`
	More      string          `yaml:"more"`
	Scenarios []SmokeScenario `yaml:"scenarios"`
	Package   string          `yaml:"package"`
	Tests     []SmokeTest     `yaml:"tests"`
}

// SmokeScenario is a scenario an entry lists, with why it is the one.
type SmokeScenario struct {
	ID  string `yaml:"id"`
	Why string `yaml:"why"`
}

// SmokeTest is a unit test an entry lists, with why it is the one.
type SmokeTest struct {
	Name string `yaml:"name"`
	Why  string `yaml:"why"`
}

// ErrSmoke is a smoke file that is not a list of entries.
var ErrSmoke = errors.New("the smoke file is not a list of entries")

// ParseSmoke reads the smoke file's text: a list of entries, none for an
// empty file.
func ParseSmoke(text []byte) ([]Entry, error) {
	var entries []Entry
	if err := yaml.Unmarshal(text, &entries); err != nil {
		return nil, errors.Join(ErrSmoke, err)
	}
	return entries, nil
}

// The rules a finding breaks.
const (
	Unlisted    = "smoke.unlisted"
	NoFile      = "smoke.no-file"
	NoScenario  = "smoke.no-scenario"
	NotLive     = "smoke.not-live"
	MoreMissing = "smoke.more-missing"
	NoPackage   = "smoke.no-package"
	NoTest      = "smoke.no-test"
)

// Finding is a way the smoke file is not complete, live or current.
type Finding struct {
	Rule string
	// Subject is the feature file, from the feature folder, or the
	// language's package it is about.
	Subject string
	// ID is the scenario or the Test the finding names, "" for none.
	ID string
	// Package is true when Subject is a package.
	Package bool
}

// Report is what holding the smoke file to the project found: the problems,
// and how many feature files, scenarios and unit tests it lists.
type Report struct {
	Findings  []Finding
	Files     int
	Scenarios int
	UnitTests int
	// Language is the language the unit tests are of, "" for none.
	Language string
}

// Project is what the smoke file is held to: the feature files and the
// language's unit-test packages the project holds.
type Project struct {
	Features []Feature
	Packages []Package
	Language string
}

// Check holds entries to the project: every feature file with a live
// scenario has an entry, every ID is a live scenario of its file, an entry
// of more than one says why, and every file, package and unit test an entry
// names is there. A project with no feature file needs an entry for every
// package with a test.
func Check(entries []Entry, p Project) Report {
	r := Report{Language: p.Language}
	features := map[string]Feature{}
	for _, f := range p.Features {
		features[f.File] = f
	}
	packages := map[string]Package{}
	for _, pkg := range p.Packages {
		packages[pkg.Name] = pkg
	}
	listed := map[string]bool{}
	for _, e := range entries {
		if e.File != "" {
			r.checkFile(e, features)
			listed[e.File] = true
		}
		if e.Package != "" {
			r.checkPackage(e, packages)
			listed[e.Package] = true
		}
	}
	for _, f := range p.Features {
		if f.Live() && !listed[f.File] {
			r.Findings = append(r.Findings, Finding{Rule: Unlisted, Subject: f.File})
		}
	}
	if len(p.Features) == 0 {
		for _, pkg := range p.Packages {
			if len(pkg.Tests) > 0 && !listed[pkg.Name] {
				r.Findings = append(r.Findings, Finding{Rule: Unlisted, Subject: pkg.Name, Package: true})
			}
		}
	}
	return r
}

func (r *Report) checkFile(e Entry, features map[string]Feature) {
	f, ok := features[e.File]
	if !ok {
		r.Findings = append(r.Findings, Finding{Rule: NoFile, Subject: e.File})
		return
	}
	r.Files++
	for _, s := range e.Scenarios {
		found, ok := f.Find(s.ID)
		switch {
		case !ok:
			r.Findings = append(r.Findings, Finding{Rule: NoScenario, Subject: e.File, ID: Tag(s.ID)})
		case !found.Live:
			r.Findings = append(r.Findings, Finding{Rule: NotLive, Subject: e.File, ID: Tag(s.ID)})
		default:
			r.Scenarios++
		}
	}
	if len(e.Scenarios) > 1 && strings.TrimSpace(e.More) == "" {
		r.Findings = append(r.Findings, Finding{Rule: MoreMissing, Subject: e.File})
	}
}

func (r *Report) checkPackage(e Entry, packages map[string]Package) {
	pkg, ok := packages[e.Package]
	if !ok || len(pkg.Tests) == 0 {
		r.Findings = append(r.Findings, Finding{Rule: NoPackage, Subject: e.Package, Package: true})
		return
	}
	for _, t := range e.Tests {
		if slices.Contains(pkg.Tests, t.Name) {
			r.UnitTests++
			continue
		}
		r.Findings = append(r.Findings, Finding{Rule: NoTest, Subject: e.Package, ID: t.Name, Package: true})
	}
}

// Gather reads the project from files under features, the feature folder,
// and the first of languages the project is of, and holds smokePath's file
// to it: a smoke file that is not there is an empty one.
func Gather(ctx context.Context, files Files, languages []Language, features, smokePath string) ([]Entry, Project, error) {
	var p Project
	dir := strings.Trim(path.Clean(features), "/")
	if dir == "." {
		dir = ""
	}
	names, err := files.List(ctx, dir)
	if err != nil {
		return nil, p, err
	}
	for _, name := range names {
		if path.Ext(name) != ".feature" {
			continue
		}
		text, found, err := files.Read(ctx, name)
		if err != nil {
			return nil, p, err
		}
		if found {
			p.Features = append(p.Features, ParseFeature(strings.TrimPrefix(strings.TrimPrefix(name, dir), "/"), text))
		}
	}
	for _, l := range languages {
		packages, applies, err := l.Packages(ctx, files)
		if err != nil {
			return nil, p, err
		}
		if applies {
			p.Packages, p.Language = packages, l.Name()
			break
		}
	}
	text, found, err := files.Read(ctx, smokePath)
	if err != nil || !found {
		return nil, p, err
	}
	entries, err := ParseSmoke(text)
	return entries, p, err
}
