package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NormalizePath expands the home directory and resolves a path
// to a clean, absolute path.
func NormalizePath(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("get home directory: %w", err)
		}

		path = filepath.Join(home, strings.TrimPrefix(path, "~"))
	}

	return filepath.Abs(path)
}
