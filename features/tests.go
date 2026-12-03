// The steps of tests.feature: the language-neutral tests command group,
// judged from what itos-cc prints and the files it leaves, as every step
// here, from the outside. A scenario lays its project out with the shared
// steps (history.go's `"name" holds:`), runs itos-cc with the shared run
// step and reads the problems with the shared problem steps, so its own
// steps are the ones only tests.feature needs.
package features

import "github.com/cucumber/godog"

// testsFeature declares tests.feature's steps, testsSteps, which
// tools/bin/assemble lists in steps_gen.go.
var testsFeature = featureFile{Name: "tests.feature", Steps: testsSteps}

func testsSteps(_ *godog.ScenarioContext, _ *world) {
}
