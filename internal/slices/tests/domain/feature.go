package domain

import (
	"regexp"
	"slices"
	"strings"
)

// Scenario is a scenario of a feature file.
type Scenario struct {
	// ID is the tag, with its @, such as @ID-CART-01, "" when it has none.
	ID string
	// Line is the line of the scenario's keyword, from 1.
	Line int
	// Live is false for a scenario tagged @wip, itself or by its feature or
	// rule.
	Live bool
	// Tags are all its tags, its own, its rule's and its feature's, in that
	// order of reading, with their @.
	Tags []string
}

// Feature is a feature file: its name from the feature folder and its
// scenarios.
type Feature struct {
	File      string
	Scenarios []Scenario
}

// Live is whether the file has a live scenario.
func (f Feature) Live() bool {
	for _, s := range f.Scenarios {
		if s.Live {
			return true
		}
	}
	return false
}

// Has is whether the scenario carries the tag, written with or without its @.
func (s Scenario) Has(tag string) bool {
	return slices.Contains(s.Tags, Tag(tag))
}

// Find is the scenario with the ID id, written with or without its @.
func (f Feature) Find(id string) (Scenario, bool) {
	id = Tag(id)
	for _, s := range f.Scenarios {
		if s.ID == id {
			return s, true
		}
	}
	return Scenario{}, false
}

// Tag is a tag written with its @.
func Tag(id string) string {
	id = strings.TrimSpace(id)
	if !strings.HasPrefix(id, "@") {
		return "@" + id
	}
	return id
}

var idTag = regexp.MustCompile(`^@ID-[A-Za-z0-9]+-[0-9]+$`)

// keywords begin a line of a feature file's structure.
const (
	featureKeyword = "Feature:"
	ruleKeyword    = "Rule:"
	wip            = "@wip"
)

// ParseFeature reads the feature file file from its text: each scenario's
// tags are its own, its rule's and its feature's, and lines inside a
// docstring are never read as structure.
func ParseFeature(file string, text []byte) Feature {
	f := Feature{File: file}
	var pending, featureTags, ruleTags []string
	fence := ""
	for n, line := range strings.Split(string(text), "\n") {
		line = strings.TrimSpace(line)
		if fence != "" {
			if line == fence {
				fence = ""
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, `"""`):
			fence = `"""`
		case strings.HasPrefix(line, "```"):
			fence = "```"
		case strings.HasPrefix(line, "@"):
			pending = append(pending, tagsOf(line)...)
		case strings.HasPrefix(line, featureKeyword):
			featureTags, ruleTags, pending = pending, nil, nil
		case strings.HasPrefix(line, ruleKeyword):
			ruleTags, pending = pending, nil
		case isScenario(line):
			f.add(n+1, pending, featureTags, ruleTags)
			pending = nil
		case line != "" && !strings.HasPrefix(line, "#"):
			// A step, a table, Background, Examples: tags before one belong
			// to no scenario.
			pending = nil
		}
	}
	return f
}

func (f *Feature) add(line int, own, feature, rule []string) {
	all := append(append(append([]string{}, feature...), rule...), own...)
	scenario := Scenario{Line: line, Live: true, Tags: all}
	for _, tag := range all {
		if tag == wip {
			scenario.Live = false
		}
		if scenario.ID == "" && idTag.MatchString(tag) {
			scenario.ID = tag
		}
	}
	f.Scenarios = append(f.Scenarios, scenario)
}

// isScenario is whether line starts a scenario: Scenario:, Scenario Outline:,
// Scenario Template: or Example:, never Examples:.
func isScenario(line string) bool {
	for _, keyword := range []string{"Scenario:", "Scenario Outline:", "Scenario Template:", "Example:"} {
		if strings.HasPrefix(line, keyword) {
			return true
		}
	}
	return false
}

// tagsOf are the tags of a tag line, up to a comment.
func tagsOf(line string) []string {
	if i := strings.Index(line, " #"); i >= 0 {
		line = line[:i]
	}
	var tags []string
	for _, word := range strings.Fields(line) {
		if strings.HasPrefix(word, "@") {
			tags = append(tags, word)
		}
	}
	return tags
}
