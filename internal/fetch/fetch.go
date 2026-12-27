// Package fetch turns what the user pasted (a GitHub issue URL, a Slack permalink, or plain
// text) into the source.json a run starts from.
package fetch

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Source struct {
	Kind      string          `json:"kind"` // github_issue | slack | raw_url | raw
	URL       string          `json:"url,omitempty"`
	FetchedAt time.Time       `json:"fetched_at"`
	Payload   json.RawMessage `json:"payload"`
}

var (
	slackRe   = regexp.MustCompile(`(?i)^https?://[a-z0-9.-]+\.slack\.com/archives/([A-Z0-9]+)/p(\d+)/?(?:[?#]\S*)?$`)
	threadTS  = regexp.MustCompile(`^[0-9]+\.[0-9]{6}$`)
	dashRunRe = regexp.MustCompile(`-+`)
)

func Fetch(raw string) (*Source, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "-" {
		return nil, errors.New("empty source: pass a GitHub issue URL, a Slack permalink, or the request as text")
	}
	if issue, _ := parseIssueURL("", raw); issue != nil {
		return fetchGitHubIssue(raw, issue)
	}
	if m := slackRe.FindStringSubmatch(raw); m != nil {
		return fetchSlackPermalink(raw, m[1], m[2])
	}
	if u, err := url.Parse(raw); err == nil && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && u.Host != "" {
		payload, err := json.Marshal(map[string]string{
			"url":  raw,
			"note": "No content fetched. Use an authorized integration or ask the user to paste the request.",
		})
		if err != nil {
			return nil, err
		}
		return &Source{
			Kind:      "raw_url",
			URL:       raw,
			FetchedAt: time.Now().UTC(),
			Payload:   payload,
		}, nil
	}
	payload, err := json.Marshal(map[string]string{"text": raw})
	if err != nil {
		return nil, err
	}
	return &Source{
		Kind:      "raw",
		FetchedAt: time.Now().UTC(),
		Payload:   payload,
	}, nil
}

func fetchGitHubIssue(raw string, issue *issueURL) (*Source, error) {
	args := []string{"issue", "view", issue.number, "--repo", issue.owner + "/" + issue.repo, "--json", "number,title,body,labels,comments,url,author"}
	cmd := exec.Command("gh", args...)
	// os/exec keeps the last value for duplicate keys. Pin even github.com when
	// the user's default is an Enterprise instance.
	cmd.Env = append(os.Environ(), "GH_HOST="+issue.host)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("gh issue view failed: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("gh issue view: %w", err)
	}
	return &Source{
		Kind:      "github_issue",
		URL:       raw,
		FetchedAt: time.Now().UTC(),
		Payload:   json.RawMessage(out),
	}, nil
}

func fetchSlackPermalink(raw, channel, pTS string) (*Source, error) {
	// Deterministic stub: record ids for the agent/MCP to fill. Live Slack API needs tokens.
	if len(pTS) < 7 {
		return nil, fmt.Errorf("invalid slack timestamp in URL")
	}
	ts := pTS[:len(pTS)-6] + "." + pTS[len(pTS)-6:]
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("invalid Slack permalink: check the URL or paste the thread text")
	}
	parent := u.Query().Get("thread_ts")
	if parent == "" {
		parent = ts
	} else if !threadTS.MatchString(parent) {
		return nil, errors.New("invalid Slack thread_ts: check the permalink or paste the thread text")
	}
	payload, err := json.Marshal(map[string]string{
		"channel":   channel,
		"ts":        ts,
		"thread_ts": parent,
		"note":      "No content fetched. Read the thread via a Slack integration (channel + thread_ts) or ask the user to paste it before intake.",
	})
	if err != nil {
		return nil, err
	}
	return &Source{
		Kind:      "slack",
		URL:       raw,
		FetchedAt: time.Now().UTC(),
		Payload:   payload,
	}, nil
}

func WriteSource(path string, src *Source) error {
	data, err := json.MarshalIndent(src, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}

func SlugFromSource(src *Source, _ string) string {
	if src.Kind == "github_issue" {
		var p struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
		}
		_ = json.Unmarshal(src.Payload, &p)
		title := sanitizeSlug(p.Title)
		if title == "" {
			title = "issue"
		}
		return fmt.Sprintf("gh-%d-%s", p.Number, truncate(title, 40))
	}
	// Slugs appear in public branch names and PR titles. Never derive them
	// from private text or links, even when two runs start in the same second.
	return "run-" + strings.ToLower(rand.Text())
}

func sanitizeSlug(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else if r == ' ' || r == '_' || r == '/' {
			b.WriteByte('-')
		}
	}
	out := dashRunRe.ReplaceAllString(b.String(), "-")
	return strings.Trim(out, "-")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
