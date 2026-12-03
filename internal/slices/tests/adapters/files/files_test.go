package files_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/adapters/files"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

func TestDiskPassesTheFilesContract(t *testing.T) {
	porttest.FilesContract(t, func(t *testing.T, texts map[string]string) domain.Files {
		root := t.TempDir()
		for name, text := range texts {
			path := filepath.Join(root, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return files.Disk{Root: root}
	})
}
