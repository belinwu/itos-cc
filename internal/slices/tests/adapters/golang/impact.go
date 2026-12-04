package golang

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os/exec"
	"path"
	"slices"
	"strings"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Global is whether the file is go.mod or go.sum at the project's root,
// which a change to can change every test.
func (Language) Global(name string) bool { return name == "go.mod" || name == "go.sum" }

// Impact is what a changed Go file reaches: its package, a ./ path from the
// root, and for a _test.go file the Test functions whose lines changed on
// the change's text, and whether lines outside every Test function did. A
// file that is no Go file has no package.
func (Language) Impact(change domain.Change) domain.Impact {
	if path.Ext(change.Path) != ".go" {
		return domain.Impact{}
	}
	pkg := "."
	if dir := path.Dir(change.Path); dir != "." {
		pkg = "./" + dir
	}
	if !strings.HasSuffix(change.Path, "_test.go") {
		return domain.Impact{Package: pkg, Source: true}
	}
	impact := domain.Impact{Package: pkg}
	fset := token.NewFileSet()
	var file *ast.File
	if !change.Deleted {
		file, _ = parser.ParseFile(fset, change.Path, change.Text, parser.SkipObjectResolution|parser.ParseComments)
	}
	if file == nil {
		impact.Outside = true
		return impact
	}
	type span struct {
		name        string
		first, last int
	}
	var tests []span
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !isTest(fn) {
			continue
		}
		first := fn.Pos()
		if fn.Doc != nil {
			first = fn.Doc.Pos()
		}
		tests = append(tests, span{fn.Name.Name, fset.Position(first).Line, fset.Position(fn.End()).Line})
	}
	lines := strings.Split(string(change.Text), "\n")
	for _, h := range change.Hunks {
		if h.Count == 0 {
			// Lines deleted: the test they were deleted from, or none.
			found := false
			for _, t := range tests {
				if h.Touches(t.first, t.last, false) {
					found = true
					impact.Tests = append(impact.Tests, t.name)
				}
			}
			impact.Outside = impact.Outside || !found
			continue
		}
		for line := h.Start; line < h.Start+h.Count; line++ {
			found := line > len(lines) || strings.TrimSpace(lines[line-1]) == ""
			for _, t := range tests {
				if line >= t.first && line <= t.last {
					found = true
					impact.Tests = append(impact.Tests, t.name)
				}
			}
			impact.Outside = impact.Outside || !found
		}
	}
	slices.Sort(impact.Tests)
	impact.Tests = slices.Compact(impact.Tests)
	return impact
}

// listed is the part of go list -json's package this reads.
type listed struct {
	ImportPath string
	ForTest    string
	Imports    []string
	Module     *struct {
		Path string
		Main bool
	}
}

// Importers are the packages of the module in Dir that import each package,
// from go list -test -deps: a package's test variants count for the package,
// so a test's imports are its package's. Packages are named as ./ paths.
func (l Language) Importers(ctx context.Context) (map[string][]string, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-e", "-test", "-deps", "-json", "./...")
	cmd.Dir = l.Dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var packages []listed
	for decoder := json.NewDecoder(bytes.NewReader(out)); ; {
		var p listed
		if err := decoder.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		packages = append(packages, p)
	}
	return reverse(packages), nil
}

// reverse is the importers of each package of the main module.
func reverse(packages []listed) map[string][]string {
	module := ""
	for _, p := range packages {
		if p.Module != nil && p.Module.Main {
			module = p.Module.Path
			break
		}
	}
	name := func(importPath string) (string, bool) {
		importPath, _, _ = strings.Cut(importPath, " [")
		if importPath == module {
			return ".", true
		}
		rest, ok := strings.CutPrefix(importPath, module+"/")
		return "./" + rest, module != "" && ok
	}
	importers := map[string][]string{}
	for _, p := range packages {
		// The test binary of a package is no package of the module.
		if strings.HasSuffix(strings.SplitN(p.ImportPath, " [", 2)[0], ".test") {
			continue
		}
		self := p.ImportPath
		if p.ForTest != "" {
			self = p.ForTest
		}
		importer, ok := name(self)
		if !ok {
			continue
		}
		for _, imported := range p.Imports {
			if dependency, ok := name(imported); ok && dependency != importer && !slices.Contains(importers[dependency], importer) {
				importers[dependency] = append(importers[dependency], importer)
			}
		}
	}
	return importers
}
