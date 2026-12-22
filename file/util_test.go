package file_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tessellated-io/pickaxe/file"
)

func TestNormalizePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		path string
		want string
	}{
		{"home", "~", home},
		{"home trailing slash", "~/", home},
		{"home child", "~/foo", filepath.Join(home, "foo")},
		{"home parent", "~/..", filepath.Dir(home)},
		{"home traversal", "~/foo/../bar", filepath.Join(home, "bar")},
		{"current directory", ".", cwd},
		{"parent directory", "..", filepath.Dir(cwd)},
		{"relative path", "foo", filepath.Join(cwd, "foo")},
		{"explicit relative path", "./foo", filepath.Join(cwd, "foo")},
		{"relative parent", "../foo", filepath.Join(cwd, "..", "foo")},
		{"absolute path", "/tmp/foo", "/tmp/foo"},
		{"absolute traversal", "/tmp/foo/../bar", "/tmp/bar"},
		{"redundant separators", "/tmp//foo", "/tmp/foo"},
		{"trailing slash", "/tmp/foo/", "/tmp/foo"},
		{"root", "/", "/"},
		{"empty path", "", cwd},
		{"literal tilde", "~foo", filepath.Join(cwd, "~foo")},
		{"embedded tilde", "foo/~bar", filepath.Join(cwd, "foo/~bar")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := file.NormalizePath(tt.path)
			if err != nil {
				t.Fatal(err)
			}

			if got != tt.want {
				t.Errorf("NormalizePath(%q) = %q, want %q",
					tt.path, got, tt.want)
			}
		})
	}
}

func TestNormalizePathMissingHome(t *testing.T) {
	t.Setenv("HOME", "")

	if _, err := file.NormalizePath("~/foo"); err == nil {
		t.Fatal("expected error when HOME is unset")
	}
}
