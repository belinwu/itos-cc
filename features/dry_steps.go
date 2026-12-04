// The steps of dry.feature's step text scenarios (slice-89): the feature
// files a project holds and the step findings itos-cc dry reports of them,
// judged from what it prints and the .metrics/dry.json it writes.
package features

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

const (
	basketFeature = `Feature: Basket
  Scenario: Add
    When the customer adds the product to the basket
  Scenario: Add again
    When the customer adds the product to the basket
`
	checkoutFeature = `Feature: Checkout
  Scenario: Add
    When the customer adds a product to the basket
`
	cartFeature = `Feature: Cart
  Scenario: Buy apples
    Given I log in as "alice"
    And I open the cart
    And I add 2 apples
    Then the total is "3.00"
  Scenario: Buy more apples
    Given I log in as "bob"
    And I open the cart
    And I add 5 apples
    Then the receipt is sent
`
)

func stepSteps(sc *godog.ScenarioContext, d *dryState) {
	sc.Step(`^basket\.feature and checkout\.feature hold near-duplicate step texts$`, func() error {
		return d.writeFiles(map[string]string{"basket.feature": basketFeature, "checkout.feature": checkoutFeature})
	})
	sc.Step(`^basket\.feature repeats one step text in two scenarios$`, func() error {
		return d.writeFile("basket.feature", basketFeature)
	})
	sc.Step(`^cart\.feature repeats a 3-step sequence in two scenarios$`, func() error {
		return d.writeFile("cart.feature", cartFeature)
	})
	sc.Step(`^\.metrics/dry\.json has no "steps" key$`, d.snapshotHasNoSteps)
	sc.Step(`^the "steps" object holds the empty lists "similar" and "sequences"$`, d.stepsAreEmpty)
	sc.Step(`^"steps" lists each similar group with (.+), and texts with their uses by (.+)$`, d.listsSimilar)
	sc.Step(`^"steps" lists each repeated sequence with its steps and its places by (.+)$`, d.listsSequences)
}

// stepsObject is the "steps" object of the run's stdout.
func (d *dryState) stepsObject() (map[string]any, error) {
	object, err := d.w.json()
	if err != nil {
		return nil, err
	}
	steps, ok := object["steps"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("stdout has no \"steps\" object\n%s", d.w.report())
	}
	return steps, nil
}

func (d *dryState) snapshotHasNoSteps() error {
	raw, err := d.w.readIn(d.w.last.dir, ".metrics/dry.json")
	if err != nil {
		return fmt.Errorf("the run wrote no .metrics/dry.json: %v", err)
	}
	var snapshot map[string]any
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return err
	}
	if _, has := snapshot["steps"]; has {
		return fmt.Errorf(`.metrics/dry.json has a "steps" key: %s`, raw)
	}
	return nil
}

func (d *dryState) stepsAreEmpty() error {
	steps, err := d.stepsObject()
	if err != nil {
		return err
	}
	for _, key := range []string{"similar", "sequences"} {
		if list, ok := steps[key].([]any); !ok || len(list) != 0 {
			return fmt.Errorf("%q is %v, not an empty list\n%s", key, steps[key], d.w.report())
		}
	}
	return nil
}

// entriesHold is whether entries is a list whose objects each hold keys.
func entriesHold(entries any, what string, keys []string) error {
	list, ok := entries.([]any)
	if !ok || len(list) == 0 {
		return fmt.Errorf("%s is %v, not a list with entries", what, entries)
	}
	for _, e := range list {
		entry, ok := e.(map[string]any)
		if !ok {
			return fmt.Errorf("an entry of %s is %v, not an object", what, e)
		}
		for _, key := range keys {
			if _, has := entry[key]; !has {
				return fmt.Errorf("an entry of %s has no %q: %v", what, key, entry)
			}
		}
	}
	return nil
}

// listed splits a sentence's list of keys, "a, b, and c".
func listed(sentence string) []string {
	var keys []string
	for _, word := range strings.FieldsFunc(sentence, func(r rune) bool { return r == ',' || r == ' ' }) {
		if word != "and" {
			keys = append(keys, word)
		}
	}
	return keys
}

func (d *dryState) listsSimilar(groupKeys, useKeys string) error {
	steps, err := d.stepsObject()
	if err != nil {
		return err
	}
	if err := entriesHold(steps["similar"], `"similar"`, slices.Concat(listed(groupKeys), []string{"texts"})); err != nil {
		return err
	}
	for _, g := range steps["similar"].([]any) {
		texts := g.(map[string]any)["texts"]
		if err := entriesHold(texts, `"texts"`, []string{"text", "uses"}); err != nil {
			return err
		}
		for _, t := range texts.([]any) {
			if err := entriesHold(t.(map[string]any)["uses"], `"uses"`, listed(useKeys)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (d *dryState) listsSequences(placeKeys string) error {
	steps, err := d.stepsObject()
	if err != nil {
		return err
	}
	if err := entriesHold(steps["sequences"], `"sequences"`, []string{"steps", "places"}); err != nil {
		return err
	}
	for _, s := range steps["sequences"].([]any) {
		if err := entriesHold(s.(map[string]any)["places"], `"places"`, listed(placeKeys)); err != nil {
			return err
		}
	}
	return nil
}
