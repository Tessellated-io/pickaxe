// Package buildinfo reports the version and provenance of the running binary.
package buildinfo

import (
	"runtime"
	"runtime/debug"
)

// Set by go-tooling at link time with -X github.com/tessellated-io/pickaxe/buildinfo.version=...
var version string

// Info describes the main program, regardless of which package calls Read.
type Info struct {
	Version     string // Product version, or "dev" for an untagged go-tooling build.
	GitRevision string // Full commit hash, or "unknown" if unavailable.
	GoVersion   string // Go toolchain used to build the binary.
	Dirty       bool   // Whether Go recorded uncommitted changes.
}

// Read returns the linked product version and Go's build metadata.
// Without a linker stamp, it falls back to the main module's version.
func Read() Info {
	build, _ := debug.ReadBuildInfo()
	return fromBuildInfo(version, build)
}

func fromBuildInfo(stamp string, build *debug.BuildInfo) Info {
	info := Info{
		Version:     stamp,
		GitRevision: "unknown",
		GoVersion:   runtime.Version(),
	}

	if build != nil {
		if info.Version == "" {
			info.Version = build.Main.Version
		}
		if build.GoVersion != "" {
			info.GoVersion = build.GoVersion
		}
		for _, setting := range build.Settings {
			switch setting.Key {
			case "vcs.revision":
				info.GitRevision = setting.Value
			case "vcs.modified":
				info.Dirty = setting.Value == "true"
			}
		}
	}

	if info.Version == "" || info.Version == "(devel)" {
		info.Version = "dev"
	}
	// Go already marks its own module versions with +dirty.
	if info.Dirty && (stamp != "" || info.Version == "dev") {
		info.Version += "-dirty"
	}

	return info
}
