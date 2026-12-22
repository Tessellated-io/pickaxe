package file_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/file"
	"github.com/tessellated-io/pickaxe/log"
)

func TestSafeWrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())

	var logs bytes.Buffer
	logger := log.Default()
	logger.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	path := filepath.Join(home, "config.yml")

	require.NoError(t, file.SafeWrite("~/config.yml", []byte("original"), logger))
	assert.Contains(t, logs.String(), "level=INFO")
	assert.Contains(t, logs.String(), path)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, fs.FileMode(0o600), info.Mode().Perm())

	logs.Reset()
	require.NoError(t, file.SafeWrite(path, []byte("replacement"), logger))
	assert.Contains(t, logs.String(), "level=WARN")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "original", string(data))
}

func TestSafeWrite_EmptyFile(t *testing.T) {
	t.Chdir(t.TempDir())
	logger := log.NewLogger("silent")

	require.NoError(t, file.SafeWrite("empty", nil, logger))
	require.NoError(t, file.SafeWrite("empty", []byte("replacement"), logger))

	data, err := os.ReadFile("empty")
	require.NoError(t, err)
	assert.Empty(t, data)
}

func TestSafeWrite_ExistingEntries(t *testing.T) {
	dir := t.TempDir()
	logger := log.NewLogger("silent")
	require.NoError(t, file.SafeWrite(dir, []byte("data"), logger))
	require.DirExists(t, dir)

	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(target, link))

	require.NoError(t, file.SafeWrite(link, []byte("data"), logger))
	assert.NoFileExists(t, target)

	require.NoError(t, os.WriteFile(target, []byte("original"), 0o600))
	require.NoError(t, file.SafeWrite(link, []byte("replacement"), logger))
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "original", string(data))
	got, err := os.Readlink(link)
	require.NoError(t, err)
	assert.Equal(t, target, got)
}

func TestSafeWrite_RequiresLogger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	assert.Error(t, file.SafeWrite(path, nil, nil))
	assert.Error(t, file.SafeWrite(path, nil, &log.Logger{}))
	assert.NoFileExists(t, path)
}

func TestSafeWrite_Errors(t *testing.T) {
	logger := log.NewLogger("silent")
	missing := filepath.Join(t.TempDir(), "missing", "config.yml")
	assert.ErrorIs(t, file.SafeWrite(missing, nil, logger), fs.ErrNotExist)

	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	assert.Error(t, file.SafeWrite("~/config.yml", nil, logger))
}

func TestSafeWrite_ConcurrentWriters(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	var logs bytes.Buffer
	logger := log.Default()
	logger.Logger = slog.New(slog.NewTextHandler(&logs, nil))

	const writers = 16
	start := make(chan struct{})
	results := make(chan error, writers)
	inputs := make([][]byte, writers)
	for i := range writers {
		inputs[i] = bytes.Repeat([]byte(fmt.Sprintf("writer %d\n", i)), 1024)
		go func() {
			<-start
			results <- file.SafeWrite(path, inputs[i], logger)
		}()
	}

	close(start)
	for range writers {
		assert.NoError(t, <-results)
	}

	assert.Equal(t, 1, bytes.Count(logs.Bytes(), []byte("level=INFO ")))
	assert.Equal(t, writers-1, bytes.Count(logs.Bytes(), []byte("level=WARN ")))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, inputs, data)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}
