package domain

import (
	"reflect"
	"testing"
)

func feature(file, text string) FeatureText {
	return FeatureText{File: file, Text: []byte(text)}
}

func TestNormalizeWritesValuesAsPlaceholders(t *testing.T) {
	for in, want := range map[string]string{
		`I run "itos-cc dry" with 3 files`: "I run <_> with <_> files",
		`the cart  holds <count> items`:    "the cart holds <_> items",
		`the total is 4.50 euros`:          "the total is <_> euros",
		`it is 'quoted'`:                   "it is <_>",
		`order66 is kept`:                  "order66 is kept",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSimilarStepsGroupTextsAtOrAboveTheThreshold(t *testing.T) {
	files := []FeatureText{
		feature("a.feature", "Feature: A\n  Scenario: One\n    Given the cart holds 2 items\n    Then the grand total is shown\n"),
		feature("b.feature", "Feature: B\n  Scenario: Two\n    Given the cart holds 7 item\n    And the cart holds 2 items\n    Then the total is shown\n    And I wait\n"),
	}
	got := FindSteps(files, nil, 0.82)
	if len(got.Similar) != 1 {
		t.Fatalf("Similar = %+v, want one group", got.Similar)
	}
	g := got.Similar[0]
	if g.MinScore != 1 || g.MaxScore != 1 || len(g.Texts) != 2 {
		t.Fatalf("group = %+v, want two texts scoring 1", g)
	}
	if g.Texts[0].Text != "the cart holds <_> item" || len(g.Texts[0].Uses) != 1 || g.Texts[0].Uses[0].Line != 3 {
		t.Errorf("first text = %+v", g.Texts[0])
	}
	if g.Texts[1].Text != "the cart holds <_> items" || len(g.Texts[1].Uses) != 2 {
		t.Errorf("second text = %+v, want two uses", g.Texts[1])
	}
	if low := FindSteps(files, nil, 1.01); len(low.Similar) != 0 {
		t.Errorf("above the best score still reported %+v", low.Similar)
	}
}

func TestOneTextUsedAgainIsNoFinding(t *testing.T) {
	files := []FeatureText{feature("a.feature", "Feature: A\n  Scenario: One\n    Given I log in as \"a\"\n  Scenario: Two\n    Given I log in as \"b\"\n")}
	if got := FindSteps(files, nil, 0.5); len(got.Similar) != 0 || len(got.Sequences) != 0 {
		t.Errorf("FindSteps = %+v, want nothing", got)
	}
}

func TestWordlessStepsAreNotCompared(t *testing.T) {
	files := []FeatureText{feature("a.feature", "Feature: A\n  Scenario: One\n    Given 1\n    And \"x\"\n    And <y>\n")}
	if got := FindSteps(files, nil, 0); len(got.Similar) != 0 {
		t.Errorf("Similar = %+v, want none", got.Similar)
	}
}

const sequenceFeature = `Feature: Cart
  Background:
    Given a shop
  Rule: Buying
    Scenario: One
      Given I log in as "a"
      And I open the cart
      And I add 2 apples
      And I pay
      Then I am done
    Scenario Outline: Two
      Given I log in as "<who>"
      And I open the cart
      And I add 3 apples
      And I pay
      Then I leave
      Examples:
        | who |
        | b   |
  Scenario: Three
    Given I log in as "c"
    And I open the cart
    And I add 4 apples
    Then I stop
`

func TestARunIsReportedBesideALongerOneOnlyWhenItRepeatsMoreOften(t *testing.T) {
	got := FindSteps([]FeatureText{feature("c.feature", sequenceFeature)}, nil, 0.82)
	want := []StepSequence{
		{
			Steps:  []string{"I log in as <_>", "I open the cart", "I add <_> apples", "I pay"},
			Places: []Place{{File: "c.feature", Scenario: 5, StartLine: 6, EndLine: 9}, {File: "c.feature", Scenario: 11, StartLine: 12, EndLine: 15}},
		},
		{
			Steps:      []string{"I log in as <_>", "I open the cart", "I add <_> apples"},
			Places:     []Place{{File: "c.feature", Scenario: 5, StartLine: 6, EndLine: 8}, {File: "c.feature", Scenario: 11, StartLine: 12, EndLine: 14}, {File: "c.feature", Scenario: 20, StartLine: 21, EndLine: 23}},
			Background: true,
		},
	}
	if !reflect.DeepEqual(got.Sequences, want) {
		t.Errorf("Sequences = %+v, want %+v", got.Sequences, want)
	}
}

func TestARunOnlyInsideALongerRepeatedRunIsQuiet(t *testing.T) {
	text := "Feature: F\n  Scenario: A\n    Given a b\n    And c d\n    And e f\n    And g h\n  Scenario: B\n    Given a b\n    And c d\n    And e f\n    And g h\n"
	got := FindSteps([]FeatureText{feature("f.feature", text)}, nil, 0.82)
	if len(got.Sequences) != 1 || len(got.Sequences[0].Steps) != 4 || !got.Sequences[0].Background {
		t.Errorf("Sequences = %+v, want the 4-step run alone", got.Sequences)
	}
}

func TestARunIsNoBackgroundCandidateWhenAScenarioOfItsFileStartsElsewhere(t *testing.T) {
	text := "Feature: F\n  Scenario: A\n    Given a b\n    And c d\n    And e f\n  Scenario: B\n    Given a b\n    And c d\n    And e f\n  Scenario: C\n    Given x y\n"
	got := FindSteps([]FeatureText{feature("f.feature", text)}, nil, 0.82)
	if len(got.Sequences) != 1 || got.Sequences[0].Background {
		t.Errorf("Sequences = %+v, want one that is no Background candidate", got.Sequences)
	}
}

func TestFocusKeepsFindingsWithAUseInAFocusFile(t *testing.T) {
	files := []FeatureText{
		feature("a.feature", "Feature: A\n  Scenario: S\n    Given the cart holds 2 items\n    And I a b\n    And I c d\n    And I e f\n"),
		feature("b.feature", "Feature: B\n  Scenario: S\n    Given the cart holds 2 item\n    And I a b\n    And I c d\n    And I e f\n"),
		feature("c.feature", "Feature: C\n  Scenario: S\n    Given the cart holds 2 items\n"),
	}
	if got := FindSteps(files, map[string]bool{"c.feature": true}, 0.82); len(got.Similar) != 1 || len(got.Sequences) != 0 {
		t.Errorf("focus c = %+v, want the similar group only", got)
	}
	if got := FindSteps(files, map[string]bool{"a.feature": true}, 0.82); len(got.Similar) != 1 || len(got.Sequences) != 1 {
		t.Errorf("focus a = %+v, want both", got)
	}
	if got := FindSteps(files, map[string]bool{"zzz.feature": true}, 0.82); len(got.Similar) != 0 || len(got.Sequences) != 0 {
		t.Errorf("focus elsewhere = %+v, want none", got)
	}
}

func TestAFileGherkinRefusesHoldsNoStepAndIsListedUnparsed(t *testing.T) {
	files := []FeatureText{feature("bad.feature", "not gherkin\n"), feature("empty.feature", "# nothing\n")}
	got := FindSteps(files, nil, 0.82)
	if len(got.Similar) != 0 || len(got.Sequences) != 0 || len(got.Unparsed) != 1 || got.Unparsed[0].File != "bad.feature" || got.Unparsed[0].Message == "" {
		t.Errorf("FindSteps = %+v", got)
	}
	if got := FindSteps(files, map[string]bool{"other.feature": true}, 0.82); len(got.Unparsed) != 0 {
		t.Errorf("focus elsewhere lists %+v", got.Unparsed)
	}
}

func TestRenamedNamesEachFile(t *testing.T) {
	s := Steps{
		Similar:   []SimilarSteps{{Texts: []StepText{{Uses: []StepUse{{File: "a"}}}}}},
		Sequences: []StepSequence{{Places: []Place{{File: "b"}}}},
	}
	r := s.Renamed(func(f string) string { return "/" + f })
	if r.Similar[0].Texts[0].Uses[0].File != "/a" || r.Sequences[0].Places[0].File != "/b" || s.Similar[0].Texts[0].Uses[0].File != "a" {
		t.Errorf("Renamed = %+v of %+v", r, s)
	}
}
