package features

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"
)

func (q *strictMutation) reportOnlySteps(sc *godog.ScenarioContext) {
	w := q.m.w
	sc.Step(`^a project with two distinct mutants that survive their tests$`, func() error {
		return q.reportOnlyProject(true, false)
	})
	sc.Step(`^a committed project with one selectable mutant that survives its tests$`, func() error {
		return q.reportOnlyCounted(false)
	})
	sc.Step(`^a committed change adding an executable line the tests do not reach$`, func() error {
		return q.reportOnlyChanged()
	})
	sc.Step(`^a project whose original tests fail before mutation$`, func() error {
		return q.reportOnlyProject(false, true)
	})
	sc.Step(`^a committed project whose configured test list command fails$`, func() error {
		return q.reportOnlyCounted(true)
	})
	sc.Step(`^I run mutation run with (--report-only[^\"]*) on that (?:project|change)$`, func(flags string) error {
		return q.run("mutation run --workers 1 " + flags + " " + q.file)
	})
	sc.Step(`^the report names each surviving site on a separate line$`, func() error {
		return reportSurvivorLines(w.stdout, "main.go:3:", "main.go:4:")
	})
	sc.Step(`^stdout is the usual mutation JSON report identifying the survivor$`, func() error {
		a, err := w.json()
		if err != nil {
			return err
		}
		selected := objectList(a, "selected")
		if len(selected) != 1 || selected[0]["outcome"] != "survived" || selected[0]["file"] != q.file || selected[0]["function"] != "Compare" || selected[0]["original"] != ">" || selected[0]["replacement"] != ">=" {
			return fmt.Errorf("missing counted survivor: %s", w.report())
		}
		return q.finding(a, "mutation.survived", "Compare", 3)
	})
	sc.Step(`^a separate survivor line identifies that site without mixing text into stdout$`, func() error {
		a, err := w.json()
		if err != nil {
			return err
		}
		return reportSurvivorLines(w.stderr, fmt.Sprint(objectList(a, "selected")[0]["identity"]))
	})
	sc.Step(`^the JSON report identifies the uncovered line$`, func() error {
		a, err := w.json()
		if err != nil {
			return err
		}
		want := []string{fmt.Sprintf("mutation.uncovered-statement %s:%d", q.file, q.changed.addedLine)}
		if !slices.Equal(strictChangedFacts(a), want) {
			return fmt.Errorf("missing changed-line finding %v: %s", want, w.report())
		}
		return nil
	})
	sc.Step(`^the JSON report identifies the baseline failure and the command exits non-zero$`, func() error {
		return q.reportOnlyFailure("mutation.baseline-failed")
	})
	sc.Step(`^the JSON report identifies the failed preparation and the command exits non-zero$`, func() error {
		return q.reportOnlyFailure("count.preparation-failed")
	})
}

func reportSurvivorLines(output string, sites ...string) error {
	var lines []string
	for line := range strings.SplitSeq(output, "\n") {
		if strings.Contains(strings.ToLower(line), "survived") && strings.Contains(line, ">=") {
			lines = append(lines, line)
		}
	}
	if len(lines) != len(sites) {
		return fmt.Errorf("want %d separate survivor lines, got %v in %q", len(sites), lines, output)
	}
	for _, site := range sites {
		matches := 0
		for _, line := range lines {
			if strings.Contains(line, site) {
				matches++
			}
		}
		if matches != 1 {
			return fmt.Errorf("want one survivor line for %s, got %v", site, lines)
		}
	}
	return nil
}

func (q *strictMutation) reportOnlyFailure(rule string) error {
	w := q.m.w
	a, err := w.json()
	if err != nil {
		return err
	}
	for _, problem := range checkProblems(a) {
		if problem["rule"] == rule && w.exit != 0 && a["ok"] == false {
			return nil
		}
	}
	return fmt.Errorf("want a failed run with %s: %s", rule, w.report())
}

func (q *strictMutation) reportOnlyProject(two, baselineFails bool) error {
	source := countedListedSubject
	test := "package main\nimport \"testing\"\nfunc TestValues(t *testing.T) { if !Compare(6) { t.Fatal(\"Compare\") } }\n"
	profile := strings.ReplaceAll(countedOneProfile, "example.com/ownership", "example.com/strict")
	tests := Tests{Language: "go", Command: "go test -count=1 -failfast ./.", Surviving: []Site{{File: q.file, Line: 3, Original: ">", Replacement: ">="}}}
	if two {
		source += "func Other(n int) bool { return n > 9 }\n"
		test = strings.Replace(test, "!Compare(6)", "!Compare(6) || !Other(10)", 1)
		profile += "example.com/strict/main.go:4.26,4.40 1 1\n"
		tests.Surviving = append(tests.Surviving, Site{File: q.file, Line: 4, Original: ">", Replacement: ">="})
	}
	if baselineFails {
		test = strings.Replace(test, "!Compare(6)", "!Compare(6) || testing.CoverMode() == \"\"", 1)
		tests.Baseline = "Compare baseline fails"
	}
	if err := q.goProject(source, test, profile); err != nil {
		return err
	}
	return q.m.w.d.Tests(q.m.w.dir, tests)
}

func (q *strictMutation) reportOnlyCounted(listFails bool) error {
	w := q.m.w
	if err := w.d.Counted(); err != nil {
		return err
	}
	if err := q.reportOnlyProject(false, false); err != nil {
		return err
	}
	if listFails {
		if err := w.write("itos-cc.yaml", countedListedConfig); err != nil {
			return err
		}
		if err := w.write("testdata/list.go", "package main\nimport \"os\"\nfunc main() { os.Exit(1) }\n"); err != nil {
			return err
		}
		tests := Tests{Language: "go", Command: "go test -count=1 ./e2e -args -tests={pattern}", Listed: &ListedTests{ListFails: true}}
		if err := w.d.Tests(w.dir, tests); err != nil {
			return err
		}
	}
	if err := w.git("init", "-q", "-b", "main"); err != nil {
		return err
	}
	return q.s.commit("report-only fixture")
}

func (q *strictMutation) reportOnlyChanged() error {
	if err := q.changedProject("go"); err != nil {
		return err
	}
	if err := q.changedCommit(); err != nil {
		return err
	}
	e := q.changed
	if err := q.s.replace(q.file, e.added[0], e.added[1]); err != nil {
		return err
	}
	if err := q.s.commit("add uncovered changed line"); err != nil {
		return err
	}
	return q.changedDeclarations(true)
}
