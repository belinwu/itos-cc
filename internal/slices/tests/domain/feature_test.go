package domain_test

import (
	"slices"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func ids(f domain.Feature, live bool) []string {
	var out []string
	for _, s := range f.Scenarios {
		if s.Live == live && s.ID != "" {
			out = append(out, s.ID)
		}
	}
	return out
}

func TestParseFeatureTagsEachScenarioByItsOwnFeatureAndRuleTags(t *testing.T) {
	text := `@area
Feature: Cart

  @ID-CART-01
  Scenario: live

  @ID-CART-02 @wip # later
  Scenario Outline: held back
    Given <x>

    @ID-CART-09
    Examples:
      | x |

  Rule: stock
  @ID-CART-03
  Example: kept

  @wip
  Rule: not yet
    @ID-CART-04
    Scenario: held by its rule

  Scenario: no id at all
`
	f := domain.ParseFeature("cart.feature", []byte(text))
	if got, want := ids(f, true), []string{"@ID-CART-01", "@ID-CART-03"}; !slices.Equal(got, want) {
		t.Errorf("live = %q, want %q", got, want)
	}
	if got, want := ids(f, false), []string{"@ID-CART-02", "@ID-CART-04"}; !slices.Equal(got, want) {
		t.Errorf("held back = %q, want %q", got, want)
	}
	if !f.Live() {
		t.Error("a file with live scenarios is not live")
	}
}

func TestParseFeatureReadsNoStructureInsideADocstring(t *testing.T) {
	text := "Feature: Nested\n\n  @ID-A-01\n  Scenario: outer\n    Given a file:\n      \"\"\"\n      @ID-A-02\n      Scenario: inner\n      \"\"\"\n    And code:\n      ```\n      @ID-A-03\n      Scenario: fenced\n      ```\n"
	f := domain.ParseFeature("nested.feature", []byte(text))
	if got, want := ids(f, true), []string{"@ID-A-01"}; !slices.Equal(got, want) {
		t.Errorf("live = %q, want %q", got, want)
	}
}

func TestAFeatureWithOnlyHeldBackScenariosIsNotLive(t *testing.T) {
	f := domain.ParseFeature("later.feature", []byte("Feature: Later\n\n  @ID-L-01 @wip\n  Scenario: x\n"))
	if f.Live() {
		t.Error("a file of @wip scenarios is live")
	}
}

func TestParseFeatureKeepsAScenarioWithNoIDItsLineAndItsOwnFeatureAndRuleTags(t *testing.T) {
	text := "@smoke\nFeature: Cart\n\n  Scenario: bare\n\n  @core\n  Rule: stock\n  @wip\n  Scenario: held\n"
	f := domain.ParseFeature("cart.feature", []byte(text))
	if len(f.Scenarios) != 2 || f.Scenarios[0].Line != 4 || f.Scenarios[1].Line != 9 {
		t.Fatalf("scenarios = %+v", f.Scenarios)
	}
	bare, held := f.Scenarios[0], f.Scenarios[1]
	if !bare.Live || !bare.Has("@smoke") || !bare.Has("smoke") || bare.Has("@core") {
		t.Errorf("bare = %+v", bare)
	}
	if held.Live || !held.Has("@smoke") || !held.Has("@core") {
		t.Errorf("held = %+v", held)
	}
}
