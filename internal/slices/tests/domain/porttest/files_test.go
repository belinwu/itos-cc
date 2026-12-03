package porttest_test

import (
	"testing"

	"github.com/donvargax/itos-cc/internal/slices/tests/domain"
	"github.com/donvargax/itos-cc/internal/slices/tests/domain/porttest"
)

func TestTheFakePassesTheFilesContract(t *testing.T) {
	porttest.FilesContract(t, func(_ *testing.T, texts map[string]string) domain.Files { return porttest.Files(texts) })
}
