// Package version reports which build of the simple-factory CLI is running.
package version

import "runtime/debug"

// release is set by a release build:
//
//	go build -ldflags "-X github.com/naveenachyuta/simple-factory/internal/version.release=v1.2.3"
var release string

// Get returns the version recorded in run metrics, the load manifest and eval results, and
// printed by `simple-factory --version`. A release build says its tag. A binary installed with
// `go install …@v1.2.3` says the module version Go recorded. Anything else is "dev".
func Get() string {
	if release != "" {
		return release
	}
	return fromBuildInfo(debug.ReadBuildInfo())
}

func fromBuildInfo(info *debug.BuildInfo, ok bool) string {
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
