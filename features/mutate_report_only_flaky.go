package features

import (
	"fmt"
	"strings"
)

// flakyReported is whether the last run's JSON report, whatever its exit
// status, holds one mutation.flaky problem for the place mutant at its
// boundary with outcomes, its runs' in run order (bug-14).
func (p *sampleMutation) flakyReported(first, second string) error {
	obj, err := p.object()
	if err != nil {
		return err
	}
	for _, problem := range checkProblems(obj) {
		if problem["rule"] == "mutation.flaky" && fmt.Sprint(problem["outcomes"]) == fmt.Sprint([]any{first, second}) && problem["line"] == float64(5) && problem["column"] == float64(9) {
			return nil
		}
	}
	return fmt.Errorf("want a mutation.flaky with outcomes %s, %s\n%s", first, second, p.s.m.w.report())
}

// flakyLineOnStderr is whether stderr holds the line of the place mutant,
// a survivor's shape with "flaky" for its verdict and its outcomes after.
func (p *sampleMutation) flakyLineOnStderr() error {
	w := p.s.m.w
	if !strings.Contains(w.stderr, "flaky `>` → `>=` in ") || !strings.Contains(w.stderr, "src/board.ts line 5 column 9: killed, survived") {
		return fmt.Errorf("stderr has no flaky line\n%s", w.report())
	}
	return nil
}

// countedFlakyReported is whether the last counted run's JSON report holds
// a mutation.flaky of Count's mutant with outcomes, whatever its exit.
func (i *identityException) countedFlakyReported(first, second string) error {
	obj, report, err := i.w.lastObject()
	if err != nil {
		return err
	}
	for _, problem := range checkProblems(obj) {
		if problem["rule"] == "mutation.flaky" && fmt.Sprint(problem["outcomes"]) == fmt.Sprint([]any{first, second}) && problem["line"] == float64(5) && problem["column"] == float64(11) {
			return nil
		}
	}
	return fmt.Errorf("want a mutation.flaky with outcomes %s, %s\n%s", first, second, report)
}

// countedFlakyLine is whether stderr holds the line of Count's mutant, a
// survivor's shape with "flaky" for its verdict and its outcomes after.
func (i *identityException) countedFlakyLine() error {
	if !strings.Contains(i.w.stderr, "flaky `<` → `<=` in ") || !strings.Contains(i.w.stderr, "board/board.go line 5 column 11: killed, survived") {
		return fmt.Errorf("stderr has no flaky line\n%s", i.w.report())
	}
	return nil
}
