// The tests are in the slice's own package. The scenarios of
// features/tests.feature hold the command through its binary and in process;
// these hold what Run does with what the ports give and fail with, through
// porttest's fake, which no scenario can make a file fail to read in.
package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/cli"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

type ports struct {
	files     domain.Files
	languages []domain.Language
	history   domain.History
}

func (p ports) TestsFiles() domain.Files          { return p.files }
func (p ports) TestsLanguages() []domain.Language { return p.languages }
func (p ports) TestsEnv() func(string) string     { return func(string) string { return "" } }
func (p ports) TestsHistory() domain.History      { return p.history }

func run(t *testing.T, files domain.Files, c Check) (code int, stdout, stderr string) {
	t.Helper()
	h, err := NewHandler(t.Context(), ports{files: files})
	if err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code = c.Run(t.Context(), &cli.UI{Stdout: &out, Stderr: &errOut}, h)
	return code, out.String(), errOut.String()
}

var cart = "Feature: Cart\n\n  @ID-CART-01\n  Scenario: a\n\n  @ID-CART-02\n  Scenario: b\n"

func TestRunSaysACompleteSmokeFileIsComplete(t *testing.T) {
	files := porttest.Files{"features/cart.feature": cart, "features/smoke.yaml": "- file: cart.feature\n  scenarios:\n    - id: \"@ID-CART-01\"\n"}
	code, stdout, stderr := run(t, files, Check{Features: "features"})
	if code != 0 || stdout != "smoke file complete: 1 feature file, 1 scenario, 0 unit tests\n" || stderr != "" {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestRunWordsEachFindingAsAProblemWithItsFix(t *testing.T) {
	files := porttest.Files{"specs/cart.feature": cart, "ci.yaml": "- file: cart.feature\n  scenarios:\n    - id: \"@ID-CART-01\"\n    - id: \"@ID-CART-07\"\n- package: ./a\n- file: gone.feature\n"}
	code, stdout, stderr := run(t, files, Check{Features: "specs", Smoke: "ci.yaml", JSON: true})
	if code != cli.CodeNo {
		t.Errorf("code = %d", code)
	}
	var object struct {
		OK       bool `json:"ok"`
		Problems []struct {
			Rule, Message, Fix, File string
		}
	}
	if err := json.Unmarshal([]byte(stdout), &object); err != nil {
		t.Fatalf("%v: %q", err, stdout)
	}
	var rules []string
	for _, p := range object.Problems {
		rules = append(rules, p.Rule)
		if p.Fix == "" || !strings.Contains(p.Fix, "ci.yaml") {
			t.Errorf("%s has fix %q, not naming the smoke file", p.Rule, p.Fix)
		}
	}
	if got, want := strings.Join(rules, " "), "smoke.no-scenario smoke.more-missing smoke.no-package smoke.no-file"; got != want || object.OK || stderr != "" {
		t.Errorf("rules %q, ok %v, stderr %q", got, object.OK, stderr)
	}
}

func TestRunWordsAPackageWithNoLanguageAndEachPackageFinding(t *testing.T) {
	files := porttest.Files{"features/smoke.yaml": "- package: ./a\n"}
	_, _, stderr := run(t, files, Check{Features: "features"})
	if !strings.Contains(stderr, "./a has no tests") {
		t.Errorf("stderr = %q", stderr)
	}
	for _, f := range []domain.Finding{
		{Rule: domain.Unlisted, Subject: "./a", Package: true},
		{Rule: domain.NoPackage, Subject: "./a", Package: true},
		{Rule: domain.NoTest, Subject: "./a", ID: "TestA", Package: true},
	} {
		if p := problemOf(f, "s.yaml", "Go"); p.Message == "" || p.Fix == "" || p.Subject("file") != "./a" {
			t.Errorf("%+v is %+v", f, p)
		}
	}
	if p := problemOf(domain.Finding{Rule: domain.NoPackage, Subject: "./a"}, "s.yaml", "Go"); !strings.Contains(p.Message, "no Go tests") {
		t.Errorf("message = %q", p.Message)
	}
}

func TestRunRefusesASmokeFileThatIsNoList(t *testing.T) {
	code, _, stderr := run(t, porttest.Files{"features/smoke.yaml": "file: a\n"}, Check{Features: "features"})
	if code != cli.CodeUsage || !strings.Contains(stderr, "features/smoke.yaml is not a list of entries") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}

type broken struct{ domain.Files }

func (broken) List(context.Context, string) ([]string, error) { return nil, errors.New("disk gone") }

func TestRunReportsAFailedPortAsInternal(t *testing.T) {
	code, _, stderr := run(t, broken{porttest.Files{}}, Check{Features: "features"})
	if code != cli.CodeInternal || !strings.Contains(stderr, "disk gone") {
		t.Errorf("code %d, stderr %q", code, stderr)
	}
}
