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
