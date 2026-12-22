package buildinfo

import (
	"runtime"
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRead(t *testing.T) {
	info := Read()
	assert.NotEmpty(t, info.Version)
	assert.NotEmpty(t, info.GitRevision)
	assert.Equal(t, runtime.Version(), info.GoVersion)
}

func TestFromBuildInfo(t *testing.T) {
	build := &debug.BuildInfo{
		GoVersion: "go1.26.11",
		Main:      debug.Module{Version: "v1.2.3"},
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "abc123"},
			{Key: "vcs.modified", Value: "false"},
		},
	}

	assert.Equal(t, Info{
		Version:     "v2.0.0",
		GitRevision: "abc123",
		GoVersion:   "go1.26.11",
	}, fromBuildInfo("v2.0.0", build))
	assert.Equal(t, "v1.2.3", fromBuildInfo("", build).Version)
	assert.Equal(t, "dev", fromBuildInfo("dev", build).Version)

	build.Settings[1].Value = "true"
	build.Main.Version = "v1.2.3+dirty"
	assert.Equal(t, "v1.2.3+dirty", fromBuildInfo("", build).Version)

	// A repository without a root go.mod can still supply VCS settings.
	build.Main.Version = "(devel)"
	assert.Equal(t, Info{
		Version:     "v2.0.0-dirty",
		GitRevision: "abc123",
		GoVersion:   "go1.26.11",
		Dirty:       true,
	}, fromBuildInfo("v2.0.0", build))
	assert.Equal(t, "dev-dirty", fromBuildInfo("", build).Version)
}

func TestMissingBuildInfo(t *testing.T) {
	assert.Equal(t, Info{
		Version:     "dev",
		GitRevision: "unknown",
		GoVersion:   runtime.Version(),
	}, fromBuildInfo("", nil))
	assert.Equal(t, "v1.0.0", fromBuildInfo("v1.0.0", nil).Version)
}
