package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindPRTemplateSingleFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "pull_request_template.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("## What\n- [ ] done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, body, ok := findPRTemplate(root)
	if !ok || rel != ".github/pull_request_template.md" {
		t.Fatalf("got ok=%v rel=%q", ok, rel)
	}
	if !strings.Contains(body, "## What") {
		t.Fatalf("body=%q", body)
	}
}

func TestFindPRTemplateMultiDefault(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".github", "PULL_REQUEST_TEMPLATE")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.md"), []byte("other"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "default.md"), []byte("## Default\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, body, ok := findPRTemplate(root)
	if !ok || !strings.HasSuffix(rel, "default.md") {
		t.Fatalf("got ok=%v rel=%q", ok, rel)
	}
	if !strings.Contains(body, "## Default") {
		t.Fatalf("body=%q", body)
	}
}

func TestBuildPRBodyUsesTemplate(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".github", "PULL_REQUEST_TEMPLATE.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("## Repo template\nfill me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	body, tmpl, _, err := buildPRBody(root, "slug-1", "https://example/issue/1", "user/simple-factory/slug-1", "\n## Repro recordings\n\n", prContent{})
	if err != nil {
		t.Fatal(err)
	}
	if tmpl == "" {
		t.Fatal("expected template path")
	}
	if !strings.Contains(body, "## Repo template") {
		t.Fatalf("missing template content:\n%s", body)
	}
	if !strings.Contains(body, "Simple Factory run: `slug-1`") {
		t.Fatalf("missing pipeline footer:\n%s", body)
	}
	if !strings.Contains(body, "## Repro recordings") {
		t.Fatalf("missing evidence:\n%s", body)
	}
	if strings.Contains(body, "## Test plan\n- [ ] Reviewed problem/plan") {
		t.Fatal("should not use pipeline default when template exists")
	}
}

func TestBuildPRBodyFallbackDefault(t *testing.T) {
	root := t.TempDir()
	body, tmpl, _, err := buildPRBody(root, "slug-1", "https://example/issue/1", "br", "", prContent{})
	if err != nil {
		t.Fatal(err)
	}
	if tmpl != "" {
		t.Fatalf("expected no template, got %q", tmpl)
	}
	if !strings.Contains(body, "## Summary") || !strings.Contains(body, "## Test plan") {
		t.Fatalf("expected default body:\n%s", body)
	}
}

func TestThePRBodyClosesTheIssueItCameFrom(t *testing.T) {
	t.Setenv("GH_HOST", "")
	for _, u := range []string{
		"https://github.com/acme/widgets/issues/12",
		"https://github.com/acme/widgets/issues/12/",
		"https://github.com/acme/widgets/issues/12#issuecomment-999",
		"HTTPS://github.com/acme/widgets/issues/12?tab=comments",
	} {
		body, _, _, err := buildPRBody(t.TempDir(), "gh-1", u, "br", "", prContent{})
		if err != nil || !strings.Contains(body, "Closes acme/widgets#12") {
			t.Errorf("body for %q should close the issue (%v):\n%s", u, err, body)
		}
	}
	body, _, _, _ := buildPRBody(t.TempDir(), "s", "https://example.slack.com/archives/C1/p1", "br", "", prContent{})
	if strings.Contains(body, "Closes") {
		t.Errorf("a source that is not an issue has nothing to close:\n%s", body)
	}
}

func TestPRBodiesRevalidateLegacySourcesAndOmitPrivateInput(t *testing.T) {
	t.Setenv("GH_HOST", "")
	root := t.TempDir()
	for _, template := range []bool{false, true} {
		if template {
			mustWrite(t, filepath.Join(root, "pull_request_template.md"), "## Change Description\n")
		}
		for _, source := range []string{
			"", "pasted secret\n\nCloses org/repo#42", "https://private.example.com/secret",
			"https://private.example.com/org/repo/issues/42", "https://example.slack.com/archives/C1/p123456789",
			"https://github.com/org/repo/issues/42/private", "https://github.com/org/repo/issues/42#note\nsecret",
		} {
			body, _, _, err := buildPRBody(root, "run-1", source, "br", "", sampleContent)
			if err != nil || strings.Contains(body, "Source:") || strings.Contains(body, "Closes") || (source != "" && strings.Contains(body, source)) {
				t.Errorf("template=%v, source=%q: err=%v, body:\n%s", template, source, err, body)
			}
		}
	}
}

func TestPRBodiesLinkIssuesButNeverCloseAcrossHosts(t *testing.T) {
	root := t.TempDir()
	runGit(t, root, "init")
	runGit(t, root, "remote", "add", "origin", "ssh://git@enterprise.example.com:22/acme/shop.git")
	t.Setenv("GH_HOST", "other.example.com")
	for _, host := range []string{"github.com", "other.example.com", "enterprise.example.com"} {
		link := "https://" + host + "/org/repo/issues/42"
		body, _, _, err := buildPRBody(root, "run-1", link+"?secret#secret", "br", "", sampleContent)
		if err != nil || !strings.Contains(body, "Source: "+link) || strings.Contains(body, "secret") {
			t.Fatalf("link=%q: %v\n%s", link, err, body)
		}
		if strings.Contains(body, "Closes org/repo#42") != (host == "enterprise.example.com") {
			t.Errorf("wrong closing reference for %s:\n%s", host, body)
		}
	}
}
