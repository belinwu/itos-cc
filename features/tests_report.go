// The steps of tests_report.feature: the tests report command, judged from
// what itos-cc prints and the files it writes. A scenario lays its reports
// out with the shared `"name" holds:` step and runs itos-cc with the shared
// run steps, so the steps here are the ones only it needs: reading a file
// the run wrote.
package features

import (
	"fmt"
	"strings"

	"github.com/cucumber/godog"
)

// testsReportFeature declares tests_report.feature's steps, testsReportSteps,
// which tools/bin/assemble lists in steps_gen.go.
var testsReportFeature = featureFile{Name: "tests_report.feature", Steps: testsReportSteps}

func testsReportSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the file "([^"]*)" says "([^"]*)"$`, func(name, text string) error {
		return w.fileSays(name, text)
	})
	sc.Step(`^the first line of its standard output is "([^"]*)"$`, func(text string) error {
		first, _, _ := strings.Cut(w.stdout, "\n")
		if first != text {
			return fmt.Errorf("the first line of its standard output is %q, not %q\n%s", first, text, w.report())
		}
		return nil
	})
	sc.Step(`^the file "([^"]*)" says:$`, func(name string, text *godog.DocString) error {
		return w.fileSays(name, text.Content)
	})
	sc.Step(`^the file "([^"]*)" does not say:$`, func(name string, text *godog.DocString) error {
		got, err := w.readIn(w.dir, name)
		if err != nil {
			return fmt.Errorf("%s cannot be read: %w\n%s", name, err, w.report())
		}
		if strings.Contains(string(got), text.Content) {
			return fmt.Errorf("%s says %q, it holds:\n%s\n%s", name, text.Content, got, w.report())
		}
		return nil
	})
}

// fileSays is whether the project's file name holds text.
func (w *world) fileSays(name, text string) error {
	got, err := w.readIn(w.dir, name)
	if err != nil {
		return fmt.Errorf("%s cannot be read: %w\n%s", name, err, w.report())
	}
	if !strings.Contains(string(got), text) {
		return fmt.Errorf("%s does not say %q, it holds:\n%s\n%s", name, text, got, w.report())
	}
	return nil
}
