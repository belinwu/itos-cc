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

func feature(file, text string) domain.Feature { return domain.ParseFeature(file, []byte(text)) }

func rules(r domain.Report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule+" "+f.Subject+" "+f.ID)
	}
	return out
}

func TestCheckCountsTheSmokeSetOfACompleteProject(t *testing.T) {
	p := domain.Project{
		Features: []domain.Feature{feature("cart.feature", "Feature: Cart\n\n  @smoke @ID-CART-01\n  Scenario: a\n\n  @smoke @ID-CART-02\n  Scenario: b\n\n  @ID-CART-03 @wip\n  Scenario: c\n")},
		Packages: []domain.Package{{Name: "./cart", Tests: []string{"TestAdd", "TestDrop"}, Smoke: []string{"TestAdd"}}},
		Language: "Go",
	}
	r := domain.Check(p, "@smoke")
	if len(r.Findings) != 0 || r.Files != 1 || r.Scenarios != 2 || r.UnitTests != 1 {
		t.Errorf("report = %+v", r)
	}
}

func TestCheckFindsAFileWithALiveScenarioAndNoLiveSmokeOne(t *testing.T) {
	p := domain.Project{Features: []domain.Feature{
		feature("a.feature", "Feature: A\n\n  @ID-A-01\n  Scenario: a\n"),
		feature("b.feature", "Feature: B\n\n  @ID-B-01\n  Scenario: a\n\n  @smoke @ID-B-02 @wip\n  Scenario: b\n"),
		feature("c.feature", "Feature: C\n\n  @ID-C-01 @wip\n  Scenario: a\n"),
		feature("d.feature", "Feature: D\n\n  Scenario: bare\n"),
	}}
	got := rules(domain.Check(p, "@smoke"))
	want := []string{"smoke.missing a.feature ", "smoke.wip b.feature @ID-B-02", "smoke.missing b.feature ", "smoke.missing d.feature "}
	if !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
}

func TestCheckNamesAWipSmokeScenarioWithNoIDByItsLine(t *testing.T) {
	p := domain.Project{Features: []domain.Feature{feature("a.feature", "@smoke\nFeature: A\n\n  @wip\n  Scenario: a\n")}}
	r := domain.Check(p, "@smoke")
	if len(r.Findings) != 1 || r.Findings[0].Rule != domain.WIP || r.Findings[0].Line != 5 || r.Findings[0].ID != "" {
		t.Errorf("findings = %+v", r.Findings)
	}
}

func TestCheckReadsTheTagItIsGiven(t *testing.T) {
	p := domain.Project{Features: []domain.Feature{feature("a.feature", "Feature: A\n\n  @core @ID-A-01\n  Scenario: a\n")}}
	if got := rules(domain.Check(p, "@smoke")); len(got) != 1 {
		t.Errorf("findings = %q", got)
	}
	if r := domain.Check(p, "@core"); len(r.Findings) != 0 || r.Scenarios != 1 {
		t.Errorf("report = %+v", r)
	}
}

func TestCheckNeedsADirectiveTestInEachPackageOnlyWithNoFeatureFile(t *testing.T) {
	packages := []domain.Package{
		{Name: "./a", Tests: []string{"TestA"}, Smoke: []string{"TestA"}},
		{Name: "./b", Tests: []string{"TestB"}},
		{Name: "./c"},
	}
	got := rules(domain.Check(domain.Project{Packages: packages}, "@smoke"))
	if !slices.Equal(got, []string{"smoke.missing ./b "}) {
		t.Errorf("findings = %q", got)
	}
	with := domain.Project{Packages: packages, Features: []domain.Feature{feature("a.feature", "Feature: A\n")}}
	if r := domain.Check(with, "@smoke"); len(r.Findings) != 0 {
		t.Errorf("findings = %+v", r.Findings)
	}
}

type language struct {
	applies      bool
	packages     []domain.Package
	err          error
	impacts      map[string]domain.Impact
	importers    map[string][]string
	importersErr error
}

func (language) Name() string { return "Go" }
func (l language) Packages(context.Context, domain.Files) ([]domain.Package, bool, error) {
	return l.packages, l.applies, l.err
}

func TestGatherReadsTheFeatureFilesUnderTheFolderAndTheFirstLanguageThatApplies(t *testing.T) {
	files := porttest.Files{"specs/cart.feature": "Feature: Cart\n\n  @ID-CART-01\n  Scenario: a\n", "specs/notes.md": "x", "specs/sub/pay.feature": "Feature: Pay\n"}
	languages := []domain.Language{language{}, language{applies: true, packages: []domain.Package{{Name: "./a"}}}}
	p, err := domain.Gather(t.Context(), files, languages, "specs/")
	if err != nil || len(p.Features) != 2 || p.Features[0].File != "cart.feature" || p.Features[1].File != "sub/pay.feature" ||
		len(p.Packages) != 1 || p.Language != "Go" {
		t.Errorf("project = %+v, err = %v", p, err)
	}
}

func TestGatherFailsWhatItsPortsFail(t *testing.T) {
	boom := errors.New("boom")
	if _, err := domain.Gather(t.Context(), porttest.Files{}, []domain.Language{language{err: boom}}, "features"); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

func (language) Key() string   { return "fake" }
func (language) Suite() string { return "./suite" }
func (language) Test(value string) (domain.TestRef, bool) {
	pkg, name, ok := strings.Cut(value, " ")
	return domain.TestRef{Package: pkg, Name: name}, ok
}
func (l language) Impact(change domain.Change) domain.Impact { return l.impacts[change.Path] }
func (l language) Importers(context.Context) (map[string][]string, error) {
	return l.importers, l.importersErr
}
func (language) Global(name string) bool  { return name == "go.mod" }
func (language) ScenarioTemplate() string { return "scenarios {tags} {report}" }
func (language) Scenarios(template string, tags, ids []string, report string) string {
	return template + " " + strings.Join(tags, "+") + " " + strings.Join(ids, "+") + " " + report
}
func (language) Unit(tests []domain.UnitTest) string {
	refs := make([]domain.TestRef, len(tests))
	for i, t := range tests {
		refs[i] = t.TestRef
	}
	return fmt.Sprint(refs)
}
