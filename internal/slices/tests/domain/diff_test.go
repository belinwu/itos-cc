package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// diffInput is planInput over a project whose cart feature, in TO, is text.
func diffInput(changes ...domain.Change) domain.PlanInput {
	in := planInput()
	in.FeaturesDir = "features"
	in.Changes = changes
	in.Importers = func() (map[string][]string, error) { return nil, nil }
	return in
}

const cartText = `Feature: Cart

  Background:
    Given a cart

  @ID-CART-01 @smoke
  Scenario: a
    When a

  # a comment
  @ID-CART-02
  Scenario: b
    When b
    Then b

  @ID-CART-03 @wip
  Scenario: c
    When c
`

func featureChange(hunks ...domain.Hunk) domain.Change {
	return domain.Change{Path: "features/cart.feature", Text: []byte(cartText), Hunks: hunks}
}

func TestDiffSelectsTheScenariosWhoseLinesChanged(t *testing.T) {
	for _, tt := range []struct {
		name  string
		hunks []domain.Hunk
		want  []string
	}{
		{"a step", []domain.Hunk{{Start: 14, Count: 1}}, []string{"@ID-CART-01", "@ID-CART-02"}},
		{"a tag line", []domain.Hunk{{Start: 11, Count: 1}}, []string{"@ID-CART-01", "@ID-CART-02"}},
		{"a deleted last step", []domain.Hunk{{Start: 14, Count: 0}}, []string{"@ID-CART-01", "@ID-CART-02"}},
		{"a wip scenario", []domain.Hunk{{Start: 18, Count: 1}}, []string{"@ID-CART-01"}},
		{"the Feature line", []domain.Hunk{{Start: 1, Count: 1}}, []string{"@ID-CART-01", "@ID-CART-02"}},
		{"the Background", []domain.Hunk{{Start: 4, Count: 1}}, []string{"@ID-CART-01", "@ID-CART-02"}},
		{"a comment between scenarios", []domain.Hunk{{Start: 10, Count: 1}}, []string{"@ID-CART-01"}},
	} {
		plan := domain.MakePlan(diffInput(featureChange(tt.hunks...)))
		if got := scenarioIDs(plan.Jobs[0]); plan.Full || !slices.Equal(got, tt.want) {
			t.Errorf("%s: scenarios = %q, full %v, want %q", tt.name, got, plan.Full, tt.want)
		}
	}
	changed := diffInput(featureChange(domain.Hunk{Start: 8, Count: 1}))
	changed.Features = []domain.Feature{domain.ParseFeature("cart.feature", []byte(cartText))}
	plan := domain.MakePlan(changed)
	if got := plan.Jobs[0].Scenarios; len(got) != 1 || got[0].ID != "@ID-CART-01" || !slices.Equal(got[0].Sources, []string{"smoke", "diff features/cart.feature"}) {
		t.Errorf("sources = %+v", got)
	}
}

func TestDiffLeavesOutFilesOutsideTheFeatureFolderAndDeletedOnes(t *testing.T) {
	outside := featureChange(domain.Hunk{Start: 1, Count: 1})
	outside.Path = "docs/cart.feature"
	deleted := featureChange()
	deleted.Deleted, deleted.Text = true, nil
	plan := domain.MakePlan(diffInput(outside, deleted))
	if got := scenarioIDs(plan.Jobs[0]); plan.Full || !slices.Equal(got, []string{"@ID-CART-01"}) {
		t.Errorf("scenarios = %q", got)
	}
}

func TestDiffSelectsTestsOfGoFiles(t *testing.T) {
	in := diffInput(
		domain.Change{Path: "cart/cart_test.go"},
		domain.Change{Path: "other/helper_test.go"},
		domain.Change{Path: "suite/steps.go"},
		domain.Change{Path: "cart/cart.go"},
		domain.Change{Path: "docs/readme.txt"},
	)
	in.Importers = func() (map[string][]string, error) {
		return map[string][]string{"./cart": {"./pay", "./suite"}, "./pay": {"./deep"}, "./deep": {"./cart"}}, nil
	}
	in.Packages = append(in.Packages, domain.Package{Name: "./pay", Tests: []string{"TestPay"}}, domain.Package{Name: "./deep", Tests: []string{"TestDeep"}}, domain.Package{Name: "./other", Tests: []string{"TestOther"}})
	in.Language = language{impacts: map[string]domain.Impact{
		"cart/cart_test.go":    {Package: "./cart", Tests: []string{"TestOther"}},
		"other/helper_test.go": {Package: "./other", Outside: true},
		"suite/steps.go":       {Package: "./suite", Source: true},
		"cart/cart.go":         {Package: "./cart", Source: true},
	}}
	plan := domain.MakePlan(in)
	if plan.Full || len(plan.Jobs) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	if got := scenarioIDs(plan.Jobs[0]); !slices.Equal(got, []string{"@ID-CART-01", "@ID-CART-02", "@ID-PAY-01"}) {
		t.Errorf("a changed step definition: scenarios = %q", got)
	}
	var got []string
	for _, item := range plan.Jobs[1].Tests {
		got = append(got, item.Package+" "+item.Name+" "+strings.Join(item.Sources, ","))
	}
	want := []string{
		"./cart  diff cart/cart.go,smoke,diff cart/cart_test.go",
		"./deep  diff cart/cart.go",
		"./other  diff other/helper_test.go",
		"./pay  diff cart/cart.go",
	}
	if !slices.Equal(got, want) {
		t.Errorf("tests = %q, want %q", got, want)
	}
}

func TestDiffPlansTheFullSuiteForADependencyOrWorkflowChange(t *testing.T) {
	plan := domain.MakePlan(diffInput(domain.Change{Path: "go.mod"}, domain.Change{Path: ".github/workflows/ci.yml"}))
	if !plan.Full || !slices.Equal(plan.Reasons, []string{"go.mod changed in the range", ".github/workflows/ci.yml changed in the range"}) {
		t.Errorf("plan = %+v", plan)
	}
}

func TestDiffPlansTheFullSuiteWhenTheImportersCannotBeListed(t *testing.T) {
	in := diffInput(domain.Change{Path: "cart/cart.go"})
	in.Language = language{impacts: map[string]domain.Impact{"cart/cart.go": {Package: "./cart", Source: true}}}
	in.Importers = func() (map[string][]string, error) { return nil, errors.New("go list: boom") }
	plan := domain.MakePlan(in)
	if !plan.Full || len(plan.Reasons) != 1 || !strings.Contains(plan.Reasons[0], "cart/cart.go changed") || !strings.Contains(plan.Reasons[0], "boom") {
		t.Errorf("plan = %+v", plan)
	}
}
