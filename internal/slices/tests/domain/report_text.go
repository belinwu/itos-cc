package domain

import (
	"fmt"
	"sort"
	"strings"
)

// Counts are how many tests passed, failed and were skipped.
func (r Run) Counts() (passed, failed, skipped int) {
	for _, t := range r.Results {
		switch t.Status {
		case StatusPassed:
			passed++
		case StatusFailed:
			failed++
		case StatusSkipped:
			skipped++
		}
	}
	return passed, failed, skipped
}

// Failures are the failed tests, a parent of a failed subtest left out: its
// subtest says what failed.
func (r Run) Failures() []Result {
	var out []Result
	for _, t := range r.Results {
		if t.Status != StatusFailed || !t.Scenario && r.hasFailedSub(t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func (r Run) hasFailedSub(parent Result) bool {
	for _, t := range r.Results {
		if t.Status == StatusFailed && t.Package == parent.Package && strings.HasPrefix(t.Name, parent.Name+"/") {
			return true
		}
	}
	return false
}

// SkippedTests are the skipped tests, each with its reason.
func (r Run) SkippedTests() []Result {
	var out []Result
	for _, t := range r.Results {
		if t.Status == StatusSkipped {
			out = append(out, t)
		}
	}
	return out
}

// Timed are the tests with a time of their own, slowest first: not a
// subtest, nor a package that failed as a whole.
func (r Run) Timed() []Result {
	var out []Result
	for _, t := range r.Results {
		if !t.Sub() && (t.Scenario || t.Name != "") {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seconds > out[j].Seconds })
	return out
}

func timing(t Result) string { return fmt.Sprintf("%.2fs  %s", t.Seconds, t.Label()) }

// Text is what the report prints: the log, the skipped tests with their
// reasons, and the timings table, slowest first.
func (r Run) Text() string {
	var b strings.Builder
	for _, line := range r.Log {
		b.WriteString(line + "\n")
	}
	skipped := r.SkippedTests()
	fmt.Fprintf(&b, "\nSkipped (%d):\n", len(skipped))
	for _, t := range skipped {
		fmt.Fprintf(&b, "  %s: %s\n", t.Label(), t.Reason)
	}
	b.WriteString("\nTimings, slowest first:\n")
	for _, t := range r.Timed() {
		b.WriteString("  " + timing(t) + "\n")
	}
	return b.String()
}

// slowest is how many tests the step summary lists by time.
const slowest = 10

// Summary is the Markdown the step summary gets: the counts, each failing
// test, each skipped test with its reason, and the slowest.
func (r Run) Summary() string {
	passed, failed, skipped := r.Counts()
	var b strings.Builder
	fmt.Fprintf(&b, "\n## Test report\n\nPassed: %d, Failed: %d, Skipped: %d\n", passed, failed, skipped)
	if failures := r.Failures(); len(failures) > 0 {
		b.WriteString("\n### Failed\n\n")
		for _, t := range failures {
			line := "- " + t.Label()
			if len(t.Failure) > 0 {
				line += ": " + t.Failure[0]
			}
			b.WriteString(line + "\n")
		}
	}
	if list := r.SkippedTests(); len(list) > 0 {
		b.WriteString("\n### Skipped\n\n")
		for _, t := range list {
			fmt.Fprintf(&b, "- %s: %s\n", t.Label(), t.Reason)
		}
	}
	if timed := r.Timed(); len(timed) > 0 {
		b.WriteString("\n### Slowest\n\n```text\n")
		for _, t := range timed[:min(slowest, len(timed))] {
			b.WriteString(timing(t) + "\n")
		}
		b.WriteString("```\n")
	}
	return b.String()
}

// NightlyJob is one job's section of a red nightly's issue body: its name
// as a heading, then each failing test with its file and the first lines of
// its failure.
func NightlyJob(job string, r Run) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s\n\n", job)
	failures := r.Failures()
	if len(failures) == 0 {
		b.WriteString("No failing tests.\n")
	}
	for _, t := range failures {
		file := t.File
		if !t.Scenario {
			file = t.FailureFile
		}
		name := "`" + t.Label() + "`"
		if t.Scenario && t.ID != "" {
			name += " " + t.Name
		}
		if file != "" {
			name += " (" + file + ")"
		}
		b.WriteString("- " + name + "\n")
		if len(t.Failure) > 0 {
			b.WriteString("  ```text\n")
			for _, line := range t.Failure {
				b.WriteString("  " + line + "\n")
			}
			b.WriteString("  ```\n")
		}
	}
	return b.String()
}
