package catalogue

import (
	"path/filepath"
	"strings"
)

// within compares canonical paths before publication can rename generated output.
func within(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
