package file

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Logger is the subset of structured logging methods used by SafeWrite.
type Logger interface {
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
}

// SafeWrite creates a file with permissions 0o600 before umask. It leaves any
// existing entry, including a symlink, untouched and returns nil. The parent
// directory must already exist and support hard links. Pass a nil logger to
// suppress logging.
func SafeWrite(path string, contents []byte, logger Logger) error {
	normalized, err := NormalizePath(path)
	if err != nil {
		return err
	}

	created, err := writeIfAbsent(normalized, contents)
	if err != nil {
		return err
	}

	if logger == nil {
		return nil
	}
	if created {
		logger.Info("wrote file", "file", normalized)
	} else {
		logger.Warn("skipping overwriting existing file", "file", normalized)
	}
	return nil
}

func writeIfAbsent(path string, contents []byte) (created bool, err error) {
	// An existing file is a successful no-op even in a read-only directory.
	if _, err := os.Lstat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}

	// Write privately in the same directory. A failed write must not leave a
	// partial file that a later call would treat as a successful initialization.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pickaxe-*")
	if err != nil {
		return false, err
	}
	defer func() {
		if removeErr := os.Remove(tmp.Name()); removeErr != nil {
			err = errors.Join(err, removeErr)
		}
	}()

	_, writeErr := tmp.Write(contents)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return false, err
	}

	// Link publishes the complete file only if nobody else created path first.
	err = os.Link(tmp.Name(), path)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	return err == nil, err
}
