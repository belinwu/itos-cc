package domain

import (
	"context"
	"path"
	"strings"
)

// DefaultSmokeTag is the tag that puts a scenario in the smoke set.
const DefaultSmokeTag = "@smoke"

// SmokeDirective is the line a Go test's doc comment holds to put the test
// in the smoke set.
const SmokeDirective = "//itoscc:smoke"

// The rules a finding breaks.
const (
	Missing = "smoke.missing"
	WIP     = "smoke.wip"
)

// Finding is a way the smoke set is not complete or live.
type Finding struct {
	Rule string
	// Subject is the feature file, from the feature folder, or the
	// language's package it is about.
	Subject string
	// ID is the scenario the finding names, "" for none.
	ID string
	// Line is the scenario's line when it has no ID, 0 otherwise.
	Line int
	// Package is true when Subject is a package.
	Package bool
}

// Report is what holding the project to its smoke set found: the problems,
// and how many feature files, scenarios and unit tests the set holds.
type Report struct {
	Findings  []Finding
	Files     int
	Scenarios int
	UnitTests int
	// Language is the language the unit tests are of, "" for none.
	Language string
}

// Project is what the smoke set is read from: the feature files and the
// language's unit-test packages the project holds.
type Project struct {
	Features []Feature
	Packages []Package
	Language string
}

// Check holds the project to its smoke set, the scenarios tagged tag and the
// unit tests with the directive: every feature file with a live scenario has
// a live one tagged, and no tagged scenario is @wip. A project with no
// feature file needs a directive test in every package with a test.
func Check(p Project, tag string) Report {
	r := Report{Language: p.Language}
	for _, f := range p.Features {
		live := 0
		for _, s := range f.Scenarios {
			switch {
			case !s.Has(tag):
			case s.Live:
				live++
			default:
				r.Findings = append(r.Findings, Finding{Rule: WIP, Subject: f.File, ID: s.ID, Line: lineOf(s)})
			}
		}
		if live > 0 {
			r.Files++
			r.Scenarios += live
		} else if f.Live() {
			r.Findings = append(r.Findings, Finding{Rule: Missing, Subject: f.File})
		}
	}
	for _, pkg := range p.Packages {
		r.UnitTests += len(pkg.Smoke)
		if len(p.Features) == 0 && len(pkg.Tests) > 0 && len(pkg.Smoke) == 0 {
			r.Findings = append(r.Findings, Finding{Rule: Missing, Subject: pkg.Name, Package: true})
		}
	}
	return r
}

// lineOf is the scenario's line when it has no ID to name it by.
func lineOf(s Scenario) int {
	if s.ID != "" {
		return 0
	}
	return s.Line
}

// Gather reads the project from files under features, the feature folder,
// and the first of languages the project is of.
func Gather(ctx context.Context, files Files, languages []Language, features string) (Project, error) {
	var p Project
	dir := strings.Trim(path.Clean(features), "/")
	if dir == "." {
		dir = ""
	}
	names, err := files.List(ctx, dir)
	if err != nil {
		return p, err
	}
	for _, name := range names {
		if path.Ext(name) != ".feature" {
			continue
		}
		text, found, err := files.Read(ctx, name)
		if err != nil {
			return p, err
		}
		if found {
			p.Features = append(p.Features, ParseFeature(strings.TrimPrefix(strings.TrimPrefix(name, dir), "/"), text))
		}
	}
	for _, l := range languages {
		packages, applies, err := l.Packages(ctx, files)
		if err != nil {
			return p, err
		}
		if applies {
			p.Packages, p.Language = packages, l.Name()
			break
		}
	}
	return p, nil
}
