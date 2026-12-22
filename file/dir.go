package file

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// CreateDirectoryIfNeeded creates the directory and any missing parents
// with permissions 0o755 before umask. If the directory already exists,
// it returns nil. If the path exists as a file, it returns ErrIsFile.
func CreateDirectoryIfNeeded(path string) error {
	normalized, err := NormalizePath(path)
	if err != nil {
		return err
	}

	exists, err := DirExists(normalized)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	return os.MkdirAll(normalized, 0o755)
}

// DirExists reports whether path exists and is a directory.
// It returns an error if path exists but is not a directory,
// or if its existence cannot be determined.
func DirExists(path string) (bool, error) {
	normalized, err := NormalizePath(path)
	if err != nil {
		return false, err
	}

	info, err := os.Stat(normalized)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if !info.IsDir() {
		return false, fmt.Errorf("%w: %s", ErrIsFile, normalized)
	}

	return true, nil
}
