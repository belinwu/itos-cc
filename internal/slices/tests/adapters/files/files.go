// Package files is the tests slice's Files adapter: the project's folder on
// the disk, which the tests command runs in.
package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
)

// Disk is the folder Root names, the working directory when it is empty.
type Disk struct{ Root string }

var _ domain.Files = Disk{}

func (d Disk) root() string {
	if d.Root == "" {
		return "."
	}
	return d.Root
}

// List is the regular files below dir, by their slash names from the
// root, sorted, leaving out the folders domain.Skipped names.
func (d Disk) List(ctx context.Context, dir string) ([]string, error) {
	var names []string
	start := filepath.Join(d.root(), filepath.FromSlash(dir))
	err := filepath.WalkDir(start, func(p string, entry fs.DirEntry, err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if p != start && domain.Skipped(entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			rel, err := filepath.Rel(d.root(), p)
			if err != nil {
				return err
			}
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	slices.Sort(names)
	return names, err
}

// Read is the file's text, found false when it is not there.
func (d Disk) Read(ctx context.Context, name string) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	text, err := os.ReadFile(d.at(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	return text, err == nil, err
}

// at is the file's place on the disk: an absolute name as it is, any other
// from the root.
func (d Disk) at(name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(d.root(), filepath.FromSlash(path.Clean(name)))
}

// Write makes the file hold text, with the folders above it.
func (d Disk) Write(ctx context.Context, name string, text []byte) error {
	return d.put(ctx, name, text, os.O_TRUNC)
}

// Append adds text to the end of the file, creating it when it is not there.
func (d Disk) Append(ctx context.Context, name string, text []byte) error {
	return d.put(ctx, name, text, os.O_APPEND)
}

func (d Disk) put(ctx context.Context, name string, text []byte, how int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	at := d.at(name)
	if err := os.MkdirAll(filepath.Dir(at), 0o750); err != nil {
		return err
	}
	f, err := os.OpenFile(at, os.O_WRONLY|os.O_CREATE|how, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(text)
	return errors.Join(err, f.Close())
}
