package file

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

func CreateDirectoryIfNeeded(configurationDirectory string) error {
	expanded, err := NormalizePath(configurationDirectory)
	if err != nil {
		return err
	}

	exists, err := DirExists(expanded)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	err = os.MkdirAll(expanded, 0o755)
	if err != nil {
		return err
	}

	return nil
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
