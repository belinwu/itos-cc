// Package domain is the tests slice's own domain: the language-neutral core
// of which tests a project's CI runs. Scenarios are Gherkin feature files
// and their @ID-... tags whatever the language; the smoke file, a commit's
// trailers and an issue's Done when lines all name those IDs. What differs
// by language, how its unit tests are named and found, sits behind
// Language, one adapter each. The domain reads no file itself: it reads the
// project through Files.
package domain

import (
	"context"
	"strings"
)

// Files is the project as the tests command reads it, the folder it runs in.
// A name is a slash-separated path from that folder.
type Files interface {
	// List is the regular files below dir, "" being the folder itself, by
	// their names from it, sorted: none when dir is not there. It leaves
	// out the folders no project's tests live in (Skipped).
	List(ctx context.Context, dir string) ([]string, error)
	// Read is the text of the file name, found false when it is not there.
	Read(ctx context.Context, name string) (text []byte, found bool, err error)
	// Write makes the file name hold text, with the folders above it, and
	// Append adds text to its end, creating it when it is not there. A name
	// may be an absolute path, as a CI's step summary is.
	Write(ctx context.Context, name string, text []byte) error
	Append(ctx context.Context, name string, text []byte) error
}

// Skipped is whether a folder named base holds no project's tests, which
// List leaves out: a hidden one, one starting with an underscore, testdata,
// vendor and node_modules.
func Skipped(base string) bool {
	return strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") ||
		base == "testdata" || base == "vendor" || base == "node_modules"
}

// Language is what differs by language: how its unit tests are found. The
// first release ships Go's.
type Language interface {
	// Name is the language as a person says it, such as "Go".
	Name() string
	// Packages are the project's unit-test packages, each with its tests,
	// read through files: applies is false, and there are none, when the
	// project is not of the language.
	Packages(ctx context.Context, files Files) (packages []Package, applies bool, err error)
}

// Package is a unit of the language's tests: Name as a smoke file names it
// (Go's, a ./ path), and the Tests it holds, sorted.
type Package struct {
	Name  string
	Tests []string
}
