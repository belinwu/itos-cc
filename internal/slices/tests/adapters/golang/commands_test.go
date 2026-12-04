package golang_test

import (
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/golang"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func TestTestReadsAPackageAndATestName(t *testing.T) {
	l := golang.Language{}
	if got, ok := l.Test("./internal/billing  TestInvoiceTotal"); !ok || got != (domain.TestRef{Package: "./internal/billing", Name: "TestInvoiceTotal"}) {
		t.Errorf("Test = %+v, %v", got, ok)
	}
	if got, ok := l.Test(". TestRoot"); !ok || got.Package != "." {
		t.Errorf("the root package = %+v, %v", got, ok)
	}
	for _, bad := range []string{"", "./a", "./a TestA extra", "./a notATest", "a TestA", "./... TestA"} {
		if _, ok := l.Test(bad); ok {
			t.Errorf("Test(%q) was read", bad)
		}
	}
}

func TestCommandsAreBuiltFromTheirParts(t *testing.T) {
	l := golang.Language{}
	if l.Key() != "go" || l.Suite() != "./features" {
		t.Errorf("key %q, suite %q", l.Key(), l.Suite())
	}
	if got, want := l.Scenarios(l.ScenarioTemplate(), []string{"@smoke", "@ID-B-2"}, []string{"@ID-A-1", "@ID-B-2"}, "r.json"), "go test ./features -godog.tags='@smoke,@ID-B-2' -godog.format=cucumber:r.json"; got != want {
		t.Errorf("Scenarios = %q, want %q", got, want)
	}
	if got, want := l.Scenarios("{ids}|{tags}|{report}|{ids}", []string{"@ID-A-1", "@ID-B-2"}, []string{"@ID-A-1", "@ID-B-2"}, "{tags}"), "ID-A-1 ID-B-2|'@ID-A-1,@ID-B-2'|{tags}|ID-A-1 ID-B-2"; got != want {
		t.Errorf("placeholders = %q, want %q", got, want)
	}
	unit := l.Unit([]domain.UnitTest{{TestRef: domain.TestRef{Package: "./a", Name: "TestB"}}, {TestRef: domain.TestRef{Package: "./a", Name: "TestA"}}, {TestRef: domain.TestRef{Package: "./a", Name: "TestB"}}, {TestRef: domain.TestRef{Package: "./b"}}, {TestRef: domain.TestRef{Package: "./c", Name: "TestC"}}, {TestRef: domain.TestRef{Package: "./c"}}})
	if want := "go test ./a -run '^(TestB|TestA)$' && go test ./b && go test ./c"; unit != want {
		t.Errorf("Unit = %q, want %q", unit, want)
	}
	skip := l.Unit([]domain.UnitTest{{TestRef: domain.TestRef{Package: "./d"}, Except: []string{"TestA", "TestB"}}, {TestRef: domain.TestRef{Package: "./d", Name: "TestC"}}})
	if want := "go test ./d -run '^(TestC)$' && go test ./d -skip '^(TestA|TestB)$'"; skip != want {
		t.Errorf("Unit with a catch-all = %q, want %q", skip, want)
	}
}
