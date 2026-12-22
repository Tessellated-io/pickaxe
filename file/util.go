package file

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NormalizePath returns a clean, absolute path.
// It expands "~" and "~/" using the current user's home directory.
// An empty path resolves to the current working directory.
// It does not resolve symbolic links or require the path to exist.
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
