package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/file"
)

func TestCreateDirectoryIfNeeded(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	cwd := t.TempDir()
	t.Chdir(cwd)

	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "absolute path",
			path:     filepath.Join(home, "absolute"),
			expected: filepath.Join(home, "absolute"),
		},
		{
			name:     "relative path",
			path:     "relative",
			expected: filepath.Join(cwd, "relative"),
		},
		{
			name:     "nested directories",
			path:     filepath.Join(home, "a", "b", "c"),
			expected: filepath.Join(home, "a", "b", "c"),
		},
		{
			name:     "home directory expansion",
			path:     "~/config",
			expected: filepath.Join(home, "config"),
		},
		{
			name:     "nested home directory expansion",
			path:     "~/nested/config",
			expected: filepath.Join(home, "nested", "config"),
		},
		{
			name:     "trailing slash",
			path:     "trailing/",
			expected: filepath.Join(cwd, "trailing"),
		},
		{
			name:     "current directory",
			path:     ".",
			expected: cwd,
		},
		{
			name:     "empty path",
			path:     "",
			expected: cwd,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := file.CreateDirectoryIfNeeded(tt.path)

			require.NoError(t, err)
			assert.DirExists(t, tt.expected)
		})
	}
}

func TestCreateDirectoryIfNeeded_Idempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")

	require.NoError(t, file.CreateDirectoryIfNeeded(path))

	// Ensure subsequent calls preserve existing contents.
	filePath := filepath.Join(path, "config.yml")
	contents := []byte("hello world")
	require.NoError(t, os.WriteFile(filePath, contents, 0o600))

	require.NoError(t, file.CreateDirectoryIfNeeded(path))

	actual, err := os.ReadFile(filePath)
	require.NoError(t, err)
	assert.Equal(t, contents, actual)
}

func TestCreateDirectoryIfNeeded_ExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing-file")
	contents := []byte("do not overwrite")

	require.NoError(t, os.WriteFile(path, contents, 0o600))

	err := file.CreateDirectoryIfNeeded(path)
	require.ErrorIs(t, err, file.ErrIsFile)

	// Ensure the existing file was not modified.
	actual, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, contents, actual)
}

func TestCreateDirectoryIfNeeded_ParentIsFile(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "existing-file")
	require.NoError(t, os.WriteFile(parent, nil, 0o600))

	err := file.CreateDirectoryIfNeeded(filepath.Join(parent, "child"))

	assert.Error(t, err)
	assert.FileExists(t, parent)
}

func TestCreateDirectoryIfNeeded_MissingHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")

	err := file.CreateDirectoryIfNeeded("~/config")

	assert.Error(t, err)
	assert.NotErrorIs(t, err, file.ErrIsFile)
}

func TestCreateDirectoryIfNeeded_InvalidPath(t *testing.T) {
	err := file.CreateDirectoryIfNeeded("invalid\x00path")

	assert.Error(t, err)
	assert.NotErrorIs(t, err, file.ErrIsFile)
}

func TestCreateDirectoryIfNeeded_DanglingSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "missing")
	link := filepath.Join(root, "link")

	require.NoError(t, os.Symlink(target, link))

	err := file.CreateDirectoryIfNeeded(link)

	assert.Error(t, err)
	assert.NoDirExists(t, target)

	// Ensure the symlink was preserved.
	actual, err := os.Readlink(link)
	require.NoError(t, err)
	assert.Equal(t, target, actual)
}

func TestDirExists(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Chdir(t.TempDir())

	dirPath := filepath.Join(home, "existing-dir")
	require.NoError(t, os.Mkdir(dirPath, 0o755))

	filePath := filepath.Join(home, "existing-file")
	require.NoError(t, os.WriteFile(filePath, nil, 0o600))

	tests := []struct {
		name    string
		path    string
		exists  bool
		wantErr error
	}{
		{
			name:   "existing directory",
			path:   dirPath,
			exists: true,
		},
		{
			name:   "missing directory",
			path:   filepath.Join(home, "missing"),
			exists: false,
		},
		{
			name:   "missing parent directory",
			path:   filepath.Join(home, "missing", "child"),
			exists: false,
		},
		{
			name:    "existing file",
			path:    filePath,
			exists:  false,
			wantErr: file.ErrIsFile,
		},
		{
			name:   "current directory",
			path:   ".",
			exists: true,
		},
		{
			name:   "home directory",
			path:   "~",
			exists: true,
		},
		{
			name:   "existing directory under home",
			path:   "~/existing-dir",
			exists: true,
		},
		{
			name:   "missing directory under home",
			path:   "~/missing",
			exists: false,
		},
		{
			name:    "existing file under home",
			path:    "~/existing-file",
			exists:  false,
			wantErr: file.ErrIsFile,
		},
		{
			name:   "empty path resolves to current directory",
			path:   "",
			exists: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exists, err := file.DirExists(tt.path)

			assert.Equal(t, tt.exists, exists)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestDirExists_Symlinks(t *testing.T) {
	root := t.TempDir()

	dirPath := filepath.Join(root, "dir")
	require.NoError(t, os.Mkdir(dirPath, 0o755))

	filePath := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(filePath, nil, 0o600))

	tests := []struct {
		name    string
		target  string
		exists  bool
		wantErr error
	}{
		{
			name:   "symlink to directory",
			target: dirPath,
			exists: true,
		},
		{
			name:    "symlink to file",
			target:  filePath,
			exists:  false,
			wantErr: file.ErrIsFile,
		},
		{
			name:   "dangling symlink",
			target: filepath.Join(root, "missing"),
			exists: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			link := filepath.Join(t.TempDir(), "link")
			require.NoError(t, os.Symlink(tt.target, link))

			exists, err := file.DirExists(link)

			assert.Equal(t, tt.exists, exists)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestDirExists_MissingHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")

	exists, err := file.DirExists("~/foo")

	assert.False(t, exists)
	assert.Error(t, err)
	assert.NotErrorIs(t, err, file.ErrIsFile)
}

func TestDirExists_InvalidPath(t *testing.T) {
	exists, err := file.DirExists("invalid\x00path")

	assert.False(t, exists)
	assert.Error(t, err)
	assert.NotErrorIs(t, err, file.ErrIsFile)
}
