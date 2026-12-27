package cli

import (
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/worktree"
)

func TestPRBranchName(t *testing.T) {
	got := prBranchName("alice", "slack-20261104-190651")
	want := "alice/simple-factory/slack-20261104-190651"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSanitizeBranchSegment(t *testing.T) {
	cases := map[string]string{
		"Alice":          "alice",
		"foo bar":        "foo-bar",
		"a@b":            "a-b",
		"...":            "",
		"already-ok_1.2": "already-ok_1.2",
	}
	for in, want := range cases {
		if got := worktree.SafeSegment(in); got != want {
			t.Errorf("sanitize(%q)=%q want %q", in, got, want)
		}
	}
}
