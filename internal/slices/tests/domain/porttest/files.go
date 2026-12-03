// Package porttest holds the in-memory fake of the tests domain's Files port
// and the contract it and its disk adapter both pass.
package porttest

import (
	"context"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Files is the project's files held in memory, by their slash names from the
// project's folder.
type Files map[string]string

var _ domain.Files = Files(nil)

// List is the files below dir, as the disk adapter lists them.
func (f Files) List(ctx context.Context, dir string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir = strings.Trim(path.Clean(dir), "/")
	if dir == "." {
		dir = ""
	}
	var names []string
	for name := range f {
		rest, below := name, true
		if dir != "" {
			rest, below = strings.CutPrefix(name, dir+"/")
		}
		if below && !skipped(rest) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// skipped is whether a folder of rest, the folders above the file, is one
// domain.Skipped names.
func skipped(rest string) bool {
	folders := strings.Split(rest, "/")
	return slices.ContainsFunc(folders[:len(folders)-1], domain.Skipped)
}

// Read is the file's text.
func (f Files) Read(ctx context.Context, name string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	text, found := f[path.Clean(name)]
	return []byte(text), found, nil
}

// Write makes the file hold text.
func (f Files) Write(ctx context.Context, name string, text []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f[path.Clean(name)] = string(text)
	return nil
}

// Append adds text to the end of the file.
func (f Files) Append(ctx context.Context, name string, text []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f[path.Clean(name)] += string(text)
	return nil
}

// FilesContract holds a Files to the port's contract: it is given a fresh
// one holding the texts by name, and the files are listed below a folder in
// order, without the folders a project's tests are not in, and read, found
// or not.
func FilesContract(t *testing.T, with func(t *testing.T, texts map[string]string) domain.Files) {
	t.Helper()
	files := with(t, map[string]string{
		"go.mod":                     "module m\n",
		"features/b.feature":         "b",
		"features/a.feature":         "a",
		"features/sub/c.feature":     "c",
		"features/testdata/x.go":     "x",
		"features/.hidden/y.go":      "y",
		"features/_skip/z.go":        "z",
		"features/node_modules/n.js": "n",
		"vendor/v/v.go":              "v",
	})
	ctx := t.Context()
	list := func(dir string) []string {
		names, err := files.List(ctx, dir)
		if err != nil {
			t.Fatalf("List(%q): %v", dir, err)
		}
		return names
	}
	if got, want := list("features"), []string{"features/a.feature", "features/b.feature", "features/sub/c.feature"}; !slices.Equal(got, want) {
		t.Errorf("List(features) = %q, want %q", got, want)
	}
	if got, want := list(""), []string{"features/a.feature", "features/b.feature", "features/sub/c.feature", "go.mod"}; !slices.Equal(got, want) {
		t.Errorf("List() = %q, want %q", got, want)
	}
	if got := list("nothing"); len(got) != 0 {
		t.Errorf("List(nothing) = %q, want none", got)
	}
	text, found, err := files.Read(ctx, "features/a.feature")
	if err != nil || !found || string(text) != "a" {
		t.Errorf("Read(a.feature) = %q, %v, %v", text, found, err)
	}
	if _, found, err := files.Read(ctx, "features/none.feature"); err != nil || found {
		t.Errorf("Read(none.feature) = found %v, %v", found, err)
	}
	if err := files.Write(ctx, "out/new.txt", []byte("one")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := files.Append(ctx, "out/new.txt", []byte("two")); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if text, found, err := files.Read(ctx, "out/new.txt"); err != nil || !found || string(text) != "onetwo" {
		t.Errorf("Read after Write and Append = %q, %v, %v, want onetwo", text, found, err)
	}
	if err := files.Write(ctx, "out/new.txt", []byte("three")); err != nil {
		t.Fatalf("Write over: %v", err)
	}
	if text, _, _ := files.Read(ctx, "out/new.txt"); string(text) != "three" {
		t.Errorf("Read after Write over = %q, want three", text)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := files.List(cancelled, ""); err == nil {
		t.Error("List under a cancelled context returned no error")
	}
	if _, _, err := files.Read(cancelled, "go.mod"); err == nil {
		t.Error("Read under a cancelled context returned no error")
	}
}
