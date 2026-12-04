package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func TestDetectFormatTellsTheTwoFormatsApart(t *testing.T) {
	for text, want := range map[string]domain.Format{"[]": domain.FormatCucumber, "  {\"Action\":\"run\"}": domain.FormatGo} {
		if got, err := domain.DetectFormat([]byte(text)); err != nil || got != want {
			t.Errorf("DetectFormat(%q) = %q, %v, want %q", text, got, err, want)
		}
	}
	if _, err := domain.DetectFormat([]byte("plain")); !errors.Is(err, domain.ErrUnknownFormat) {
		t.Errorf("plain text: %v, want ErrUnknownFormat", err)
	}
	if _, err := domain.DetectFormat([]byte(" \n")); !errors.Is(err, domain.ErrUnreadable) {
		t.Errorf("empty input: %v, want ErrUnreadable", err)
	}
}

func TestReadReportRefusesInputThatDoesNotParse(t *testing.T) {
	for name, in := range map[string]struct {
		text   string
		format domain.Format
	}{
		"a go line that is not JSON": {"{\"Action\":\"run\"}\nnot json\n", ""},
		"cucumber that is cut off":   {"[{\"uri\":", ""},
		"cucumber told as go":        {"[]", domain.FormatGo},
	} {
		if _, err := domain.ReadReport([]byte(in.text), in.format, ""); !errors.Is(err, domain.ErrUnreadable) {
			t.Errorf("%s: %v, want ErrUnreadable", name, err)
		}
	}
}

func TestAPackageThatFailsAsAWholeIsAFailure(t *testing.T) {
	run, err := domain.ReadReport([]byte(
		`{"Action":"output","Package":"m/a","Output":"a.go:3:1: undefined: x\n"}`+"\n"+
			`{"Action":"fail","Package":"m/a","Elapsed":0}`+"\n"), "", "m")
	if err != nil {
		t.Fatal(err)
	}
	failures := run.Failures()
	if len(failures) != 1 || failures[0].Label() != "./a" || failures[0].FailureFile != "a.go" {
		t.Errorf("failures = %+v", failures)
	}
}

func TestASubtestFailureIsNamedInPlaceOfItsParent(t *testing.T) {
	run, err := domain.ReadReport([]byte(
		`{"Action":"fail","Package":"m","Test":"TestA/case","Elapsed":0.1}`+"\n"+
			`{"Action":"fail","Package":"m","Test":"TestA","Elapsed":0.2}`+"\n"), "", "m")
	if err != nil {
		t.Fatal(err)
	}
	if failures := run.Failures(); len(failures) != 1 || failures[0].Name != "TestA/case" {
		t.Errorf("failures = %+v", failures)
	}
	if timed := run.Timed(); len(timed) != 1 || timed[0].Name != "TestA" {
		t.Errorf("timed = %+v, want the parent alone", timed)
	}
}

func TestACucumberScenarioTakesTheWorstOfItsSteps(t *testing.T) {
	run, err := domain.ReadReport([]byte(`[{"uri":"f.feature","name":"F","elements":[
	  {"name":"b","type":"background","steps":[{"keyword":"Given ","name":"x","result":{"status":"passed","duration":1}}]},
	  {"name":"s","type":"scenario","tags":[{"name":"@wip"},{"name":"@ID-X-01"}],"steps":[
	    {"keyword":"Given ","name":"x","result":{"status":"undefined"}},
	    {"keyword":"Then ","name":"y","result":{"status":"failed","error_message":"boom"}}]}]}]`), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Results) != 1 || run.Results[0].ID != "@ID-X-01" || run.Results[0].Status != domain.StatusFailed || run.Results[0].Failure[0] != "boom" {
		t.Errorf("results = %+v", run.Results)
	}
}

func TestTimingsRefuseAFileThatIsNotTimings(t *testing.T) {
	for _, text := range []string{"nope", `{"schema": 2}`} {
		if _, err := domain.ParseTimings([]byte(text)); !errors.Is(err, domain.ErrTimings) {
			t.Errorf("ParseTimings(%q) = %v, want ErrTimings", text, err)
		}
	}
	empty, err := domain.ParseTimings(nil)
	if err != nil || !strings.Contains(string(empty.Encode()), `"schema": 1`) {
		t.Errorf("an empty file: %v, %s", err, empty.Encode())
	}
}

func TestModulePathReadsTheModuleLine(t *testing.T) {
	if got := domain.ModulePath([]byte("// c\nmodule example.com/m\n\ngo 1.22\n")); got != "example.com/m" {
		t.Errorf("ModulePath = %q", got)
	}
	if got := domain.PackagePath("example.com/m", "example.com/m"); got != "." {
		t.Errorf("PackagePath of the root = %q", got)
	}
}

const mixedRun = `{"Action":"run","Package":"m/a","Test":"TestPass"}
{"Action":"pass","Package":"m/a","Test":"TestPass","Elapsed":0.5}
{"Action":"output","Package":"m/a","Test":"TestFail","Output":"    a_test.go:9: got 3, want 4\n"}
{"Action":"fail","Package":"m/a","Test":"TestFail","Elapsed":0.1}
{"Action":"output","Package":"m/a","Test":"TestSkip","Output":"    a_test.go:12: needs a database\n"}
{"Action":"skip","Package":"m/a","Test":"TestSkip","Elapsed":0}
{"Action":"output","Package":"m/a","Test":"TestSkipBare","Output":"--- SKIP: TestSkipBare\n"}
{"Action":"skip","Package":"m/a","Test":"TestSkipBare","Elapsed":0}
{"Action":"pass","Package":"m/a","Elapsed":0.7}
`

func TestARunIsCountedAndPrinted(t *testing.T) {
	run, err := domain.ReadReport([]byte(mixedRun), domain.FormatGo, "m")
	if err != nil {
		t.Fatal(err)
	}
	if p, f, s := run.Counts(); p != 1 || f != 1 || s != 2 {
		t.Errorf("counts = %d, %d, %d", p, f, s)
	}
	text := run.Text()
	for _, want := range []string{"Skipped (2):", "./a TestSkip: needs a database", "./a TestSkipBare: no reason given", "0.50s  ./a TestPass"} {
		if !strings.Contains(text, want) {
			t.Errorf("Text lacks %q:\n%s", want, text)
		}
	}
	summary := run.Summary()
	for _, want := range []string{"Passed: 1, Failed: 1, Skipped: 2", "### Failed", "- ./a TestFail: a_test.go:9: got 3, want 4", "### Skipped", "### Slowest"} {
		if !strings.Contains(summary, want) {
			t.Errorf("Summary lacks %q:\n%s", want, summary)
		}
	}
}

func TestTheNightlyBodyNamesEachFailureWithItsFile(t *testing.T) {
	run, _ := domain.ReadReport([]byte(mixedRun), "", "m")
	body := domain.NightlyJob("go-unit-1", run)
	for _, want := range []string{"## go-unit-1", "- `./a TestFail` (a_test.go)", "got 3, want 4"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	green, _ := domain.ReadReport([]byte(`{"Action":"pass","Package":"m/a","Test":"TestX","Elapsed":0}`), "", "m")
	if body := domain.NightlyJob("j", green); !strings.Contains(body, "No failing tests.") {
		t.Errorf("a green job: %s", body)
	}
	cuke, _ := domain.ReadReport([]byte(`[{"uri":"f.feature","name":"F","elements":[{"name":"s","tags":[{"name":"@ID-X-01"}],"steps":[{"keyword":"Then ","name":"y","result":{"status":"failed","error_message":"boom"}}]}]}]`), "", "")
	if body := domain.NightlyJob("j", cuke); !strings.Contains(body, "- `@ID-X-01` s (f.feature)") {
		t.Errorf("a scenario: %s", body)
	}
}

func TestMergingKeepsOtherTestsTimes(t *testing.T) {
	timings, err := domain.ParseTimings([]byte(`{"schema":1,"go":{"unit":{"./b TestOld":2}}}`))
	if err != nil {
		t.Fatal(err)
	}
	run, _ := domain.ReadReport([]byte(mixedRun), "", "m")
	cuke, _ := domain.ReadReport([]byte(`[{"uri":"f","elements":[{"name":"s","tags":[{"name":"@ID-X-01"}],"steps":[{"result":{"status":"passed","duration":1500000000}}]},{"name":"no id","steps":[]}]}]`), "", "")
	timings.Merge(run)
	timings.Merge(cuke)
	text := string(timings.Encode())
	for _, want := range []string{`"./b TestOld": 2`, `"./a TestPass": 0.5`, `"./a": 0.7`, `"@ID-X-01": 1.5`} {
		if !strings.Contains(text, want) {
			t.Errorf("timings lack %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "no id") {
		t.Errorf("a scenario with no ID is timed:\n%s", text)
	}
}

func TestResultsAreLabelledAsTheTablesNameThem(t *testing.T) {
	for want, r := range map[string]domain.Result{
		"@ID-A-01": {Scenario: true, ID: "@ID-A-01", Name: "n"},
		"n":        {Scenario: true, Name: "n"},
		"./a":      {Package: "./a"},
		"./a T":    {Package: "./a", Name: "T"},
	} {
		if got := r.Label(); got != want {
			t.Errorf("Label = %q, want %q", got, want)
		}
	}
	if got := domain.PackagePath("other/x", "m"); got != "other/x" {
		t.Errorf("PackagePath outside the module = %q", got)
	}
	if got := domain.PackagePath("m/x", ""); got != "m/x" {
		t.Errorf("PackagePath with no module = %q", got)
	}
	if got := domain.ModulePath([]byte("go 1.22\n")); got != "" {
		t.Errorf("ModulePath with none = %q", got)
	}
}
