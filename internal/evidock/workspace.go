package evidock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type WorkspaceService struct{}

func NewWorkspaceService() *WorkspaceService {
	return &WorkspaceService{}
}

// Init creates evidence.yaml from a template, like go mod init creates go.mod.
// It never overwrites an existing file.
func (s *WorkspaceService) Init(root string) error {
	if err := os.MkdirAll(root, 0755); err != nil {
		return fmt.Errorf("create workspace dir %s: %w", root, err)
	}
	path := filepath.Join(root, "evidence.yaml")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists", path)
	} else if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if _, err := f.WriteString(defaultEvidenceYAML); err != nil {
		f.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

const defaultEvidenceYAML = `evidence: []

# Add real evidence entries when needed; init does not create evidence.
# Each entry identifies one file. Paths are relative to this workspace.
# - id: ev-001
#   product: product-a
#   requirement: update-integrity
#   path: sources/update.go
`
