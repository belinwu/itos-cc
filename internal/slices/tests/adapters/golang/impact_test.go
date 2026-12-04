package golang_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/golang"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

const testFile = `package a

import "testing"

// TestOne checks one.
//itoscc:smoke
func TestOne(t *testing.T) {
	t.Log("one")
}

func TestTwo(t *testing.T) {}

func helper() int { return 1 }
`

func TestImpactReadsWhichTestFunctionsAChangeReaches(t *testing.T) {
	l := golang.Language{}
	tests := []struct {
		name  string
		hunks []domain.Hunk
		want  domain.Impact
	}{
		{"a line of a test", []domain.Hunk{{Start: 8, Count: 1}}, domain.Impact{Package: "./pkg/a", Tests: []string{"TestOne"}}},
		{"its doc comment", []domain.Hunk{{Start: 5, Count: 2}}, domain.Impact{Package: "./pkg/a", Tests: []string{"TestOne"}}},
		{"two tests", []domain.Hunk{{Start: 8, Count: 1}, {Start: 11, Count: 1}}, domain.Impact{Package: "./pkg/a", Tests: []string{"TestOne", "TestTwo"}}},
		{"a helper", []domain.Hunk{{Start: 13, Count: 1}}, domain.Impact{Package: "./pkg/a", Outside: true}},
		{"the imports", []domain.Hunk{{Start: 3, Count: 1}}, domain.Impact{Package: "./pkg/a", Outside: true}},
		{"a blank line between tests", []domain.Hunk{{Start: 10, Count: 1}}, domain.Impact{Package: "./pkg/a"}},
		{"a line deleted inside a test", []domain.Hunk{{Start: 8, Count: 0}}, domain.Impact{Package: "./pkg/a", Tests: []string{"TestOne"}}},
		{"a line deleted after a test", []domain.Hunk{{Start: 9, Count: 0}}, domain.Impact{Package: "./pkg/a", Outside: true}},
		{"a test and a helper in one hunk", []domain.Hunk{{Start: 11, Count: 3}}, domain.Impact{Package: "./pkg/a", Tests: []string{"TestTwo"}, Outside: true}},
	}
	for _, tt := range tests {
		got := l.Impact(domain.Change{Path: "pkg/a/a_test.go", Text: []byte(testFile), Hunks: tt.hunks})
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: impact = %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestImpactOfFilesThatAreNotTestFunctions(t *testing.T) {
	l := golang.Language{}
	if got, want := l.Impact(domain.Change{Path: "a.go", Text: []byte("package a\n"), Hunks: []domain.Hunk{{Start: 1, Count: 1}}}), (domain.Impact{Package: ".", Source: true}); !reflect.DeepEqual(got, want) {
		t.Errorf("a source file = %+v", got)
	}
	if got := l.Impact(domain.Change{Path: "README.md"}); got.Package != "" {
		t.Errorf("a markdown file = %+v", got)
	}
	if got := l.Impact(domain.Change{Path: "a/a_test.go", Deleted: true}); !got.Outside || got.Package != "./a" {
		t.Errorf("a deleted test file = %+v", got)
	}
	if got := l.Impact(domain.Change{Path: "a/a_test.go", Text: []byte("package a\nfunc ("), Hunks: []domain.Hunk{{Start: 1, Count: 1}}}); !got.Outside {
		t.Errorf("a test file that does not parse = %+v", got)
	}
	if !l.Global("go.mod") || !l.Global("go.sum") || l.Global("sub/go.mod") || l.Global("main.go") {
		t.Error("Global is go.mod and go.sum at the root")
	}
}

func TestImportersAreTheMainModulesPackagesThatImportEachOneTestsIncluded(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":             "module example.com/shop\n\ngo 1.22\n",
		"billing/billing.go": "package billing\n\nfunc Total() int { return 1 }\n",
		"tax/tax.go":         "package tax\n\nimport \"example.com/shop/billing\"\n\nfunc Rate() int { return billing.Total() }\n",
		"pay/pay_test.go":    "package pay\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/billing\"\n)\n\nfunc TestPay(t *testing.T) { _ = billing.Total() }\n",
		"report/report.go":   "package report\n",
		"report/x_test.go":   "package report_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/shop/tax\"\n)\n\nfunc TestX(t *testing.T) { _ = tax.Rate() }\n",
		"main.go":            "package main\n\nimport _ \"example.com/shop/report\"\n\nfunc main() {}\n",
		"features/steps.go":  "package features\n",
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := golang.Language{Dir: dir}.Importers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"./billing": {"./pay", "./tax"},
		"./tax":     {"./report"},
		"./report":  {"."},
	}
	for _, importers := range got {
		slices.Sort(importers)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("importers = %v, want %v", got, want)
	}
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, "go.mod"), []byte("not a module\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (golang.Language{Dir: broken}).Importers(t.Context()); err == nil {
		t.Error("a broken go.mod listed")
	}
}
