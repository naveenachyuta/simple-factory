package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/fetch"
)

// GitHub PR template locations (single-file and default multi-template folder).
// See https://docs.github.com/en/communities/using-templates-to-encourage-useful-issues-and-pull-requests/creating-a-pull-request-template-for-your-repository
var prTemplateCandidates = []string{
	".github/pull_request_template.md",
	".github/PULL_REQUEST_TEMPLATE.md",
	"docs/pull_request_template.md",
	"docs/PULL_REQUEST_TEMPLATE.md",
	"pull_request_template.md",
	"PULL_REQUEST_TEMPLATE.md",
}

var prTemplateDirs = []string{
	".github/PULL_REQUEST_TEMPLATE",
	".github/pull_request_template",
	"docs/PULL_REQUEST_TEMPLATE",
	"docs/pull_request_template",
}

// findPRTemplate returns the first GitHub PR description template in the repo, if any.
// For multi-template dirs, prefers a file named default.md (any case), else the first *.md.
func findPRTemplate(repoRoot string) (relPath string, content string, ok bool) {
	for _, rel := range prTemplateCandidates {
		path := filepath.Join(repoRoot, filepath.FromSlash(rel))
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		return rel, string(data), true
	}
	for _, dirRel := range prTemplateDirs {
		dir := filepath.Join(repoRoot, filepath.FromSlash(dirRel))
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var firstMD string
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if !strings.HasSuffix(strings.ToLower(name), ".md") {
				continue
			}
			full := filepath.Join(dir, name)
			if strings.EqualFold(name, "default.md") {
				data, err := os.ReadFile(full)
				if err != nil {
					continue
				}
				return filepath.ToSlash(filepath.Join(dirRel, name)), string(data), true
			}
			if firstMD == "" {
				firstMD = full
			}
		}
		if firstMD != "" {
			data, err := os.ReadFile(firstMD)
			if err != nil {
				continue
			}
			rel, _ := filepath.Rel(repoRoot, firstMD)
			return filepath.ToSlash(rel), string(data), true
		}
	}
	return "", "", false
}

// Older runs stored the entire pasted request in source_url. Never render it
// directly, even when a template supplies the rest of the body.
func sourceLines(repoRoot, sourceURL string) string {
	link, ref := fetch.IssueReference(repoRoot, sourceURL)
	if link == "" {
		return ""
	}
	line := "Source: " + link
	if ref != "" {
		line += "\n\nCloses " + ref
	}
	return line + "\n\n"
}

// fastLaneNote tells reviewers which steps the user chose to skip, so a fast-lane PR is never mistaken for a full run.
const fastLaneNote = "\n## Fast lane\n\nThe author chose the fast lane for this simple change: repro, context, the plan and the independent review were skipped. Tests, gates, acceptance and the code gate were not.\n"

func defaultPRBody(repoRoot, slug, sourceURL, branch string, c prContent) string {
	summary := c.description()
	if summary == "" {
		summary = "Simple Factory run `" + slug + "`"
	}
	testPlan := c.testPlan()
	if testPlan == "" {
		testPlan = "- [ ] Reviewed problem/plan/review artifacts under `.simple-factory/conversations/" + slug + "/`"
	}
	return fmt.Sprintf(
		"## Summary\n%s\n\n%sBranch: `%s`\n\n## Test plan\n%s\n",
		summary, sourceLines(repoRoot, sourceURL), branch, testPlan,
	)
}

// buildPRBody uses the repo's GitHub PR template when present; otherwise the pipeline default.
// Template sections that are only a comment are filled from the run's content, and the build fails
// when one cannot be filled. It appends pipeline run metadata and any evidence sections.
// unfilled lists template sections it did not recognise and left as they were.
func buildPRBody(repoRoot, slug, sourceURL, branch, evidence string, c prContent) (body string, templateRel string, unfilled []string, err error) {
	if rel, tmpl, ok := findPRTemplate(repoRoot); ok {
		tmpl, unfilled, err = fillPRTemplate(tmpl, c)
		if err != nil {
			return "", rel, unfilled, err
		}
		var b strings.Builder
		b.WriteString(strings.TrimRight(tmpl, "\n"))
		b.WriteString("\n\n---\n\n")
		fmt.Fprintf(&b, "<!-- simple-factory -->\n")
		fmt.Fprintf(&b, "Simple Factory run: `%s`\n\n", slug)
		b.WriteString(sourceLines(repoRoot, sourceURL))
		fmt.Fprintf(&b, "Branch: `%s`\n", branch)
		fmt.Fprintf(&b, "<!-- /simple-factory -->\n")
		b.WriteString(evidence)
		return b.String(), rel, unfilled, nil
	}
	return defaultPRBody(repoRoot, slug, sourceURL, branch, c) + evidence, "", nil, nil
}
