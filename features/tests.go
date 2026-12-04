// The steps of tests.feature: the language-neutral tests command group,
// judged from what itos-cc prints and the files it leaves, as every step
// here, from the outside. A scenario lays its project out with the shared
// steps (history.go's `"name" holds:`), runs itos-cc with the shared run
// step and reads the problems with the shared problem steps, so its own
// steps are the ones only tests.feature needs: a Go project of a cart,
// a commit with a message, and reading a value of the --json object by its
// path.
package features

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// testsFeature declares tests.feature's steps, testsSteps, which
// tools/bin/assemble lists in steps_gen.go.
var testsFeature = featureFile{Name: "tests.feature", Steps: testsSteps}

func testsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a Go project of a cart feature and two packages$`, func() error { return testsCartProject(w) })
	sc.Step(`^everything is committed with the message:$`, func(message *godog.DocString) error {
		if err := w.git("add", "-A"); err != nil {
			return err
		}
		return w.git("commit", "-q", "--allow-empty", "-m", message.Content)
	})
	sc.Step(`^its JSON output has "([^"]*)" equal to (.+)$`, func(path, literal string) error {
		var want any
		if err := json.Unmarshal([]byte(literal), &want); err != nil {
			return fmt.Errorf("%s is not a JSON value: %w", literal, err)
		}
		got, err := w.jsonAt(path)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("its JSON %s is %v, not %v\n%s", path, got, want, w.report())
		}
		return nil
	})
	sc.Step(`^its JSON output has "([^"]*)" matching "([^"]*)"$`, func(path, pattern string) error {
		got, err := w.jsonAt(path)
		if err != nil {
			return err
		}
		text, ok := got.(string)
		if !ok || !regexp.MustCompile(pattern).MatchString(text) {
			return fmt.Errorf("its JSON %s is %v, which does not match %s\n%s", path, got, pattern, w.report())
		}
		return nil
	})
}

// jsonAt is the value at path in the object standard output holds, the
// keys of objects and the indexes of lists joined by dots, nil where there
// is none.
func (w *world) jsonAt(path string) (any, error) {
	object, err := w.json()
	if err != nil {
		return nil, err
	}
	var at any = object
	for _, step := range strings.Split(path, ".") {
		switch node := at.(type) {
		case map[string]any:
			at = node[step]
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(node) {
				return nil, nil
			}
			at = node[i]
		default:
			return nil, nil
		}
	}
	return at, nil
}

// testsCartProject lays out a Go module of two packages and a cart feature
// of three live scenarios and a @wip one, with a smoke file naming one of
// each kind, in a git repository, its first commit made.
func testsCartProject(w *world) error {
	files := [][2]string{
		{"go.mod", "module example.com/shop\n\ngo 1.22\n"},
		{"billing/billing_test.go", "package billing\n\nimport \"testing\"\n\nfunc TestInvoiceTotal(t *testing.T) {}\n\nfunc TestRefund(t *testing.T) {}\n"},
		{"tax/tax_test.go", "package tax\n\nimport \"testing\"\n\nfunc TestRate(t *testing.T) {}\n"},
		{"features/cart.feature", "Feature: Cart\n\n  @ID-CART-01\n  Scenario: Adding an item\n    When I add an item\n\n  @ID-CART-02\n  Scenario: Removing an item\n    When I remove an item\n\n  @ID-CART-03\n  Scenario: Emptying the cart\n    When I empty the cart\n\n  @ID-CART-04 @wip\n  Scenario: Saving the cart\n    When I save the cart\n"},
		{"features/smoke.yaml", "- file: cart.feature\n  scenarios:\n    - id: \"@ID-CART-01\"\n      why: the cart's central path\n- package: ./billing\n  tests:\n    - name: TestInvoiceTotal\n      why: the sum every invoice rests on\n"},
	}
	if err := w.git("init", "-q"); err != nil {
		return err
	}
	for _, f := range files {
		if err := w.write(f[0], f[1]); err != nil {
			return err
		}
	}
	if err := w.git("add", "-A"); err != nil {
		return err
	}
	return w.git("commit", "-q", "-m", "chore: start the shop")
}
