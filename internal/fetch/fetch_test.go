package fetch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
)

func TestSlugSanitize(t *testing.T) {
	s := sanitizeSlug("Hello World!!/Foo")
	if s != "hello-world-foo" {
		t.Fatalf("got %q", s)
	}
}

func TestRawTextSource(t *testing.T) {
	src, err := Fetch("fix the flaky timeout in worker")
	if err != nil {
		t.Fatal(err)
	}
	if src.Kind != "raw" {
		t.Fatalf("got %s", src.Kind)
	}
}

func TestSlackURLParses(t *testing.T) {
	src, err := Fetch("https://example.slack.com/archives/C123ABC/p1700000000000000")
	if err != nil {
		t.Fatal(err)
	}
	if src.Kind != "slack" {
		t.Fatalf("got %s", src.Kind)
	}
}

func TestEmptySourceSaysWhatToPass(t *testing.T) {
	for _, raw := range []string{"", "   ", "-"} {
		_, err := Fetch(raw)
		if err == nil {
			t.Fatalf("Fetch(%q) should be refused", raw)
		}
		if strings.Contains(err.Error(), "stdin") {
			t.Errorf("the message must not offer stdin, which is not supported: %v", err)
		}
	}
}

func TestUnknownURLIsKeptForTheAgentToFetch(t *testing.T) {
	src, err := Fetch("https://tracker.example.com/tickets/42")
	if err != nil {
		t.Fatal(err)
	}
	if src.Kind != "raw_url" || src.URL != "https://tracker.example.com/tickets/42" {
		t.Fatalf("got %+v", src)
	}
	var p struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(src.Payload, &p); err != nil || p.URL != src.URL {
		t.Fatalf("payload %s: %v", src.Payload, err)
	}
	// Special characters in a URL must still produce valid JSON that WriteSource can write.
	weird := "https://tracker.example.com/tickets/42?q=a\u2028b"
	src2, err := Fetch(weird)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteSource(filepath.Join(t.TempDir(), "s.json"), src2); err != nil {
		t.Fatalf("WriteSource with unicode separator in URL: %v", err)
	}
}

func TestPlainTextWithColonOrLeadingSlashIsNotTreatedAsAURL(t *testing.T) {
	for _, raw := range []string{"fix:crash", "/api/v1/users returns 500", "foo:bar"} {
		src, err := Fetch(raw)
		if err != nil {
			t.Fatalf("Fetch(%q): %v", raw, err)
		}
		if src.Kind != "raw" {
			t.Errorf("Fetch(%q) kind = %q, want raw", raw, src.Kind)
		}
	}
}

func TestSlackTimestampIsSplitIntoSecondsAndMicroseconds(t *testing.T) {
	src, err := Fetch("https://example.slack.com/archives/C123ABC/p1700000000123456")
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	}
	if err := json.Unmarshal(src.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Channel != "C123ABC" || p.TS != "1700000000.123456" {
		t.Fatalf("got %+v", p)
	}
}

func TestSlackReplyKeepsTheLinkedTimestampAndNamesTheThreadParent(t *testing.T) {
	const link = "https://example.slack.com/archives/C123ABC/p1700000000123456"
	for suffix, want := range map[string]string{
		"": "1700000000.123456",
		"?thread_ts=1699999999.000123&cid=C123ABC": "1699999999.000123",
	} {
		src, err := Fetch(link + suffix)
		if err != nil {
			t.Fatal(err)
		}
		var p map[string]string
		if err := json.Unmarshal(src.Payload, &p); err != nil {
			t.Fatal(err)
		}
		if p["ts"] != "1700000000.123456" || p["thread_ts"] != want || !strings.Contains(p["note"], "paste") {
			t.Errorf("got %v", p)
		}
	}
	if _, err := Fetch(link + "?thread_ts=not-a-time"); err == nil {
		t.Error("invalid thread_ts must not be used to look up a thread")
	}
}

func TestOnlyExactIssuePathsOnTrustedHostsAreSentToGh(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("GH_HOST", "ghe.example.com")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	const script = `#!/bin/sh
echo "$GH_HOST $*" >> calls
echo '{"number":42,"title":"Example"}'
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init"}, {"remote", "add", "origin", "git@origin.example.com:org/repo.git"}} {
		if _, err := repoutil.GitOutput(dir, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, raw := range []string{
		"https://tracker.example.com/org/repo/issues/42",
		"https://github.com:8443/org/repo/issues/42",
		"https://user@github.com/org/repo/issues/42",
		"https://github.com/org/repo/issues/42a",
		"https://github.com/org/repo/issues/42/comments",
		"https://github.com/org/repo/issues/42 and some private text",
		"https://github.com/org/repo%2Fmore/issues/42",
		"https://github.com/org/../issues/42",
		"https://github.com/org//repo/issues/42",
	} {
		src, err := Fetch(raw)
		if err != nil || src.Kind != "raw_url" {
			t.Fatalf("Fetch(%q) = %+v, %v", raw, src, err)
		}
		if got := PublishableURL(&Source{Kind: "github_issue", URL: raw}); got != "" {
			t.Errorf("published %q for invalid issue %q", got, raw)
		}
	}
	if _, err := os.Stat("calls"); !os.IsNotExist(err) {
		t.Fatal("unexpected gh invocation")
	}
	hosts := []string{"github.com", "ghe.example.com", "origin.example.com"}
	for _, host := range hosts {
		want := "https://" + host + "/org/repo/issues/42"
		src, err := Fetch(want + "/?private=secret#comment")
		if err != nil || src.Kind != "github_issue" || PublishableURL(src) != want {
			t.Fatalf("Fetch(%q) = %+v, %v", want, src, err)
		}
	}
	data, err := os.ReadFile("calls")
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(calls) != len(hosts) {
		t.Fatalf("unexpected calls: %s", data)
	}
	for i, host := range hosts {
		if !strings.HasPrefix(calls[i], host+" issue view 42 --repo org/repo ") {
			t.Errorf("expected gh pinned to %s, got %q", host, calls[i])
		}
	}
}

func TestSlugFromSource(t *testing.T) {
	issue := &Source{Kind: "github_issue", Payload: json.RawMessage(`{"number":12,"title":"Crash when the list is empty / nil"}`)}
	if got, want := SlugFromSource(issue, ""), "gh-12-crash-when-the-list-is-empty-nil"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	untitled := &Source{Kind: "github_issue", Payload: json.RawMessage(`{"number":3,"title":"!!!"}`)}
	if got, want := SlugFromSource(untitled, ""), "gh-3-issue"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPrivateSourcesNeverBecomePublicURLsOrSlugText(t *testing.T) {
	seen := make(map[string]bool)
	for _, raw := range []string{"sensitive request", "https://private.example.com/sensitive", "https://example.slack.com/archives/C1/p1700000000123456"} {
		src, err := Fetch(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := PublishableURL(src); got != "" {
			t.Errorf("published private source %q", got)
		}
		for range 2 {
			slug := SlugFromSource(src, raw)
			if seen[slug] || !strings.HasPrefix(slug, "run-") || sanitizeSlug(slug) != slug || strings.Contains(slug, "sensitive") {
				t.Errorf("expected a neutral unique slug, got %q", slug)
			}
			seen[slug] = true
		}
	}
	if got := PublishableURL(&Source{Kind: "raw_url", URL: "https://github.com/org/repo/issues/42"}); got != "" {
		t.Errorf("published an unfetched source: %q", got)
	}
}

func TestWriteSourceRoundTrips(t *testing.T) {
	src, err := Fetch("add a dark mode")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "source.json")
	if err := WriteSource(path, src); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("source should be private: %v (%v)", info, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var back Source
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.Kind != "raw" || !strings.Contains(string(back.Payload), "add a dark mode") {
		t.Fatalf("got %+v", back)
	}
}
