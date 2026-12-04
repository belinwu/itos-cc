package domain_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

func cart() domain.Feature {
	return domain.ParseFeature("cart.feature", []byte("Feature: Cart\n\n  @ID-CART-01\n  Scenario: a\n\n  @ID-CART-02\n  Scenario: b\n\n  @ID-CART-03 @wip\n  Scenario: c\n"))
}

func rules(r domain.Report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule+" "+f.Subject+" "+f.ID)
	}
	return out
}

func TestCheckCountsWhatACompleteSmokeFileLists(t *testing.T) {
	entries := []domain.Entry{
		{File: "cart.feature", More: "two paths", Scenarios: []domain.SmokeScenario{{ID: "@ID-CART-01"}, {ID: "ID-CART-02"}}},
		{Package: "./cart", Tests: []domain.SmokeTest{{Name: "TestAdd"}}},
	}
	r := domain.Check(entries, domain.Project{Features: []domain.Feature{cart()}, Packages: []domain.Package{{Name: "./cart", Tests: []string{"TestAdd"}}}, Language: "Go"})
	if len(r.Findings) != 0 || r.Files != 1 || r.Scenarios != 2 || r.UnitTests != 1 {
		t.Errorf("report = %+v", r)
	}
}

func TestCheckFindsEachWayTheSmokeFileIsStale(t *testing.T) {
	entries := []domain.Entry{
		{File: "cart.feature", Scenarios: []domain.SmokeScenario{{ID: "@ID-CART-01"}, {ID: "@ID-CART-03"}, {ID: "@ID-CART-09"}}},
		{File: "gone.feature"},
		{Package: "./cart", Tests: []domain.SmokeTest{{Name: "TestGone"}}},
		{Package: "./none"},
		{Package: "./empty"},
	}
	r := domain.Check(entries, domain.Project{Features: []domain.Feature{cart()}, Packages: []domain.Package{{Name: "./cart", Tests: []string{"TestAdd"}}, {Name: "./empty"}}})
	want := []string{
		"smoke.not-live cart.feature @ID-CART-03",
		"smoke.no-scenario cart.feature @ID-CART-09",
		"smoke.more-missing cart.feature ",
		"smoke.no-file gone.feature ",
		"smoke.no-test ./cart TestGone",
		"smoke.no-package ./none ",
		"smoke.no-package ./empty ",
	}
	if got := rules(r); !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

func TestCheckNeedsAnEntryForEachLiveFileAndWithNoFeatureEachTestedPackage(t *testing.T) {
	later := domain.ParseFeature("later.feature", []byte("Feature: Later\n\n  @ID-L-01 @wip\n  Scenario: x\n"))
	packages := []domain.Package{{Name: "./a", Tests: []string{"TestA"}}, {Name: "./b"}}
	r := domain.Check(nil, domain.Project{Features: []domain.Feature{cart(), later}, Packages: packages})
	if got, want := rules(r), []string{"smoke.unlisted cart.feature "}; !slices.Equal(got, want) {
		t.Errorf("with features: %q, want %q", got, want)
	}
	r = domain.Check(nil, domain.Project{Packages: packages})
	if got, want := rules(r), []string{"smoke.unlisted ./a "}; !slices.Equal(got, want) || !r.Findings[0].Package {
		t.Errorf("with none: %q, want %q", got, want)
	}
}

func TestParseSmokeReadsAListAndRefusesWhatIsNone(t *testing.T) {
	entries, err := domain.ParseSmoke([]byte("- file: a.feature\n  more: why\n  scenarios:\n    - id: \"@ID-A-01\"\n      why: w\n- package: ./a\n  tests:\n    - name: TestA\n      why: w\n"))
	if err != nil || len(entries) != 2 || entries[0].Scenarios[0].ID != "@ID-A-01" || entries[1].Tests[0].Name != "TestA" {
		t.Errorf("entries = %+v, %v", entries, err)
	}
	if entries, err := domain.ParseSmoke(nil); err != nil || entries != nil {
		t.Errorf("empty = %+v, %v", entries, err)
	}
	if _, err := domain.ParseSmoke([]byte("file: a.feature\n")); !errors.Is(err, domain.ErrSmoke) {
		t.Errorf("a mapping is %v, not ErrSmoke", err)
	}
}

type language struct {
	applies bool
	err     error
}

func (language) Name() string { return "Fake" }
func (l language) Packages(context.Context, domain.Files) ([]domain.Package, bool, error) {
	return []domain.Package{{Name: "./p", Tests: []string{"TestP"}}}, l.applies, l.err
}

func TestGatherReadsFeaturesFromTheFolderAndTheFirstLanguageThatApplies(t *testing.T) {
	files := porttest.Files{
		"specs/cart.feature":     "Feature: Cart\n\n  @ID-CART-01\n  Scenario: a\n",
		"specs/sub/pay.feature":  "Feature: Pay\n\n  @ID-PAY-01\n  Scenario: a\n",
		"specs/notes.txt":        "not a feature",
		"features/other.feature": "Feature: Other\n",
		"ci/smoke.yaml":          "- package: ./p\n",
	}
	entries, p, err := domain.Gather(t.Context(), files, []domain.Language{language{}, language{applies: true}}, "specs/", "ci/smoke.yaml")
	if err != nil || len(entries) != 1 || p.Language != "Fake" || len(p.Packages) != 1 {
		t.Fatalf("entries %+v, project %+v, %v", entries, p, err)
	}
	var names []string
	for _, f := range p.Features {
		names = append(names, f.File)
	}
	if want := []string{"cart.feature", "sub/pay.feature"}; !slices.Equal(names, want) {
		t.Errorf("features = %q, want %q", names, want)
	}
	if _, p, _ := domain.Gather(t.Context(), files, nil, ".", "none.yaml"); len(p.Features) != 3 || p.Features[0].File != "features/other.feature" {
		t.Errorf("from the root, features = %+v", p.Features)
	}
}

func TestGatherReturnsWhatThePortsFail(t *testing.T) {
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := domain.Gather(cancelled, porttest.Files{}, nil, "features", "s.yaml"); err == nil {
		t.Error("a cancelled listing returned no error")
	}
	boom := errors.New("boom")
	if _, _, err := domain.Gather(t.Context(), porttest.Files{}, []domain.Language{language{err: boom}}, "features", "s.yaml"); !errors.Is(err, boom) {
		t.Errorf("a language's failure = %v", err)
	}
	if _, _, err := domain.Gather(t.Context(), porttest.Files{"s.yaml": "a: b"}, nil, "features", "s.yaml"); !errors.Is(err, domain.ErrSmoke) {
		t.Errorf("a bad smoke file = %v", err)
	}
}

func (language) Key() string   { return "fake" }
func (language) Suite() string { return "./suite" }
func (language) Test(value string) (domain.TestRef, bool) {
	pkg, name, ok := strings.Cut(value, " ")
	return domain.TestRef{Package: pkg, Name: name}, ok
}
func (language) Read(line string) domain.Mentions {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "run ") {
		return domain.Mentions{Tests: []domain.TestRef{{Package: strings.TrimPrefix(line, "run ")}}}
	}
	if strings.HasPrefix(line, "bad ") {
		return domain.Mentions{Unread: 2}
	}
	return domain.Mentions{}
}
func (language) ScenarioTemplate() string { return "scenarios {tags} {report}" }
func (language) Scenarios(template string, tags, ids []string, report string) string {
	return template + " " + strings.Join(tags, "+") + " " + strings.Join(ids, "+") + " " + report
}
func (language) Unit(tests []domain.TestRef) string { return fmt.Sprint(tests) }
