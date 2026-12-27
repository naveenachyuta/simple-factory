package fetch

import (
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
)

// Match literal path segments only. Neither encoded separators nor extra path
// components can be forwarded to gh or become part of a closing reference.
var issuePattern = regexp.MustCompile(`^(?i:https?)://([a-zA-Z0-9.-]+(?::[0-9]+)?)/([a-zA-Z0-9][a-zA-Z0-9_-]*)/([a-zA-Z0-9_.-]+)/issues/([1-9][0-9]*)/?(?:[?#]\S*)?$`)

type issueURL struct {
	host, owner, repo, number string
}

func (i *issueURL) canonical() string {
	return "https://" + i.host + "/" + i.owner + "/" + i.repo + "/issues/" + i.number
}

// parseIssueURL returns a trusted issue and the repository's target host, if
// known. A pasted issue-shaped URL alone cannot select a new gh host.
func parseIssueURL(repoRoot, raw string) (*issueURL, string) {
	m := issuePattern.FindStringSubmatch(raw)
	if m == nil || m[3] == "." || m[3] == ".." {
		return nil, ""
	}
	host := strings.ToLower(m[1])
	configured := strings.ToLower(strings.TrimSpace(os.Getenv("GH_HOST")))
	target := originHost(repoRoot)
	if target == "" {
		target = configured
	}
	if host != "github.com" && host != configured && host != target {
		return nil, ""
	}
	return &issueURL{host, m[2], m[3], m[4]}, target
}

func originHost(repoRoot string) string {
	remote, err := repoutil.GitOutput(repoRoot, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	remote = strings.TrimSpace(remote)
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}
		switch u.Scheme {
		case "ssh", "git":
			return strings.ToLower(u.Hostname()) // SSH port is not the web port.
		case "https", "http":
			return strings.ToLower(u.Host)
		}
		return ""
	}
	// SCP-style [user@]host:owner/repo.git, not a local path.
	host, path, ok := strings.Cut(remote, ":")
	if !ok || path == "" || strings.Contains(host, "/") {
		return ""
	}
	if _, h, ok := strings.Cut(host, "@"); ok {
		host = h
	}
	return strings.ToLower(host)
}

// PublishableURL is the only source metadata safe to copy out of source.json.
// Drop query strings and fragments, which can contain private information.
func PublishableURL(src *Source) string {
	if src == nil || src.Kind != "github_issue" {
		return ""
	}
	issue, _ := parseIssueURL("", src.URL)
	if issue == nil {
		return ""
	}
	return issue.canonical()
}

// IssueReference revalidates a possibly legacy source_url for a PR. GitHub
// resolves owner/repo#N on the target host, never on a different instance.
func IssueReference(repoRoot, raw string) (canonical, closingRef string) {
	issue, target := parseIssueURL(repoRoot, raw)
	if issue == nil {
		return "", ""
	}
	if target == "" || target == issue.host {
		closingRef = issue.owner + "/" + issue.repo + "#" + issue.number
	}
	return issue.canonical(), closingRef
}
