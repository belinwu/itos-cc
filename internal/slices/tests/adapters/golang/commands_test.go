package golang_test

import (
	"reflect"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/golang"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

func TestReadTakesGoTestCommandsApartAsAShellDoes(t *testing.T) {
	tests := []struct {
		name string
		line string
		want domain.Mentions
	}{
		{"a package whole", "go test ./billing", domain.Mentions{Tests: []domain.TestRef{{Package: "./billing"}}}},
		{"the current package", "go test", domain.Mentions{Tests: []domain.TestRef{{Package: "."}}}},
		{"run names", "go test -count=1 ./a/ -run '^(TestA|TestB/sub)$'", domain.Mentions{Tests: []domain.TestRef{{Package: "./a", Name: "TestA"}, {Package: "./a", Name: "TestB"}}}},
		{"a flag's value after a space", "go test -timeout 5s -run TestA ./a ./b", domain.Mentions{Tests: []domain.TestRef{{Package: "./a", Name: "TestA"}, {Package: "./b", Name: "TestA"}}}},
		{"env and a redirection", "- `env CGO_ENABLED=0 GOFLAGS=-v go test ./a > out.txt 2>&1`", domain.Mentions{Tests: []domain.TestRef{{Package: "./a"}}}},
		{"an assignment before it", "FOO=1 go test ./a", domain.Mentions{Tests: []domain.TestRef{{Package: "./a"}}}},
		{"sh -c and &&", "sh -c 'go test ./a -run TestA && go test ./b'", domain.Mentions{Tests: []domain.TestRef{{Package: "./a", Name: "TestA"}, {Package: "./b"}}}},
		{"bash -ec", `bash -ec "go test ./a"`, domain.Mentions{Tests: []domain.TestRef{{Package: "./a"}}}},
		{"after ; and ||", "go test ./a; go test ./b || go test ./c", domain.Mentions{Tests: []domain.TestRef{{Package: "./a"}, {Package: "./b"}, {Package: "./c"}}}},
		{"inside $(...)", "out=$(go test ./a -run TestA)", domain.Mentions{Tests: []domain.TestRef{{Package: "./a", Name: "TestA"}}}},
		{"commas", "`go test ./a -run TestA`, go test ./b.", domain.Mentions{Tests: []domain.TestRef{{Package: "./a", Name: "TestA"}, {Package: "./b"}}}},
		{"a comma in quotes", "go test ./a -run 'TestA, TestB'", domain.Mentions{Unread: 1}},
		{"scenario IDs", "go test ./features -godog.tags='@ID-A-1,@ID-B-2'", domain.Mentions{IDs: []string{"@ID-A-1", "@ID-B-2"}}},
		{"scenarios", "go test ./features -scenarios '^@(ID-A-1)$'", domain.Mentions{IDs: []string{"@ID-A-1"}}},
		{"godog with no ID", "go test ./features -scenarios='^@(ID-TESTS-|slice-86)'", domain.Mentions{Unread: 1}},
		{"a pattern package", "go test ./...", domain.Mentions{Unread: 1}},
		{"an import path", "go test example.com/x/a", domain.Mentions{Unread: 1}},
		{"a pattern for -run", "go test ./a -run 'Test.*'", domain.Mentions{Unread: 1}},
		{"an expansion", "go test $PKG", domain.Mentions{Unread: 1}},
		{"an expansion as a value", `go test ./a -run "$NAME"`, domain.Mentions{Unread: 1}},
		{"a quote that never ends", "go test ./a -run 'TestA", domain.Mentions{Unread: 1}},
		{"two, one unreadable", "go test ./a && go test ./...", domain.Mentions{Tests: []domain.TestRef{{Package: "./a"}}, Unread: 1}},
		{"prose before it", "Run go test ./a -run TestA", domain.Mentions{Tests: []domain.TestRef{{Package: "./a", Name: "TestA"}}}},
		{"no go test at all", "all green", domain.Mentions{}},
		{"after -args", "go test ./a -args -run nothing", domain.Mentions{Tests: []domain.TestRef{{Package: "./a"}}}},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			if got := (golang.Language{}).Read(c.line); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Read(%q) = %+v, want %+v", c.line, got, c.want)
			}
		})
	}
}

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
