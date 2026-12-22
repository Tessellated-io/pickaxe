package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tessellated-io/pickaxe/file"
)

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
