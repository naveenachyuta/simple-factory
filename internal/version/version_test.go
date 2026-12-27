package version

import (
	"runtime/debug"
	"testing"
)

func TestReleaseBuildSaysItsTag(t *testing.T) {
	release = "v1.2.3"
	t.Cleanup(func() { release = "" })
	if got := Get(); got != "v1.2.3" {
		t.Errorf("got %q", got)
	}
}

func TestVersionComesFromTheModuleWhenInstalledWithGo(t *testing.T) {
	cases := []struct {
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{&debug.BuildInfo{Main: debug.Module{Version: "v0.4.0"}}, true, "v0.4.0"},
		{&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "dev"},
		{&debug.BuildInfo{}, true, "dev"},
		{nil, false, "dev"},
	}
	for _, c := range cases {
		if got := fromBuildInfo(c.info, c.ok); got != c.want {
			t.Errorf("fromBuildInfo(%+v, %v) = %q, want %q", c.info, c.ok, got, c.want)
		}
	}
}
