package watch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Exec runs a program and returns what it printed. It is a field so tests can stand in for `gh`.
type Exec func(ctx context.Context, env []string, name string, args ...string) ([]byte, error)

// RunExec is the Exec that really runs the program.
func RunExec(ctx context.Context, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return out, fmt.Errorf("%s %s: %s", name, strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return out, err
	}
	return out, nil
}

// GitHub is a Source backed by the `gh` command, so it works with GitHub Enterprise through the
// same login the user already has.
type GitHub struct {
	Host  string // empty or github.com for the public site
	Owner string
	Repo  string
	Label string
	// Limit is the most issues one List asks for. Zero means DefaultIssueLimit.
	Limit int
	Exec  Exec
}

// DefaultIssueLimit is how many issues List asks for when Limit is not set.
const DefaultIssueLimit = 50

var (
	safeLabel = regexp.MustCompile(`^[A-Za-z0-9 ._:/-]+$`)
	safeLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]*$`)
	// writeAccess are the repository permissions that may ask the agent to work.
	writeAccess = map[string]bool{"admin": true, "maintain": true, "write": true}
)

// NewGitHub checks the names that end up inside a filter expression, then returns the source.
func NewGitHub(host, owner, repo, label string, run Exec) (*GitHub, error) {
	if !safeLabel.MatchString(label) {
		return nil, fmt.Errorf("label %q has characters that are not allowed", label)
	}
	if run == nil {
		run = RunExec
	}
	return &GitHub{Host: host, Owner: owner, Repo: repo, Label: label, Exec: run}, nil
}

func (g *GitHub) env() []string {
	host := g.Host
	if host == "" {
		host = "github.com"
	}
	return []string{"GH_HOST=" + host}
}

func (g *GitHub) slug() string { return g.Owner + "/" + g.Repo }

func (g *GitHub) List(ctx context.Context) ([]Issue, error) {
	limit := g.Limit
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	out, err := g.Exec(ctx, g.env(), "gh", "issue", "list", "--repo", g.slug(), "--label", g.Label,
		"--state", "open", "--limit", strconv.Itoa(limit), "--json", "number,title,url,author,updatedAt")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		URL    string `json:"url"`
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
		UpdatedAt time.Time `json:"updatedAt"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("read gh issue list: %w", err)
	}
	issues := make([]Issue, len(raw))
	for i, r := range raw {
		issues[i] = Issue{Number: r.Number, Title: r.Title, URL: r.URL, Author: r.Author.Login, UpdatedAt: r.UpdatedAt}
	}
	return issues, nil
}

// Trusted looks at who put the label on, not who wrote the issue: a maintainer who labels an
// outsider's issue is taking responsibility for it.
func (g *GitHub) Trusted(ctx context.Context, issue Issue) (bool, string, error) {
	filter := fmt.Sprintf(`.[] | select(.event=="labeled" and .label.name==%q) | .actor.login`, g.Label)
	out, err := g.Exec(ctx, g.env(), "gh", "api", "--paginate",
		fmt.Sprintf("repos/%s/issues/%d/events", g.slug(), issue.Number), "--jq", filter)
	if err != nil {
		return false, "", err
	}
	labeler := lastLine(string(out))
	if labeler == "" {
		return false, "no one is recorded as having added the label", nil
	}
	if !safeLogin.MatchString(labeler) {
		return false, fmt.Sprintf("the label was added by %q, which is not a valid login", labeler), nil
	}
	perm, err := g.Exec(ctx, g.env(), "gh", "api",
		fmt.Sprintf("repos/%s/collaborators/%s/permission", g.slug(), labeler), "--jq", ".permission")
	if err != nil {
		// A person with no access at all gets an error here; that is an answer, not an outage.
		if strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "Not Found") {
			return false, fmt.Sprintf("%s has no access to the repository", labeler), nil
		}
		return false, "", err
	}
	level := strings.TrimSpace(string(perm))
	if !writeAccess[level] {
		return false, fmt.Sprintf("%s added the label but has %q access; write access is needed", labeler, level), nil
	}
	return true, "", nil
}

func (g *GitHub) Comment(ctx context.Context, issue Issue, body string) error {
	_, err := g.Exec(ctx, g.env(), "gh", "issue", "comment", fmt.Sprint(issue.Number), "--repo", g.slug(), "--body", body)
	return err
}

// LabeledAt reads the issue's events for the last time the trigger label was added.
func (g *GitHub) LabeledAt(ctx context.Context, issue Issue) (time.Time, error) {
	filter := fmt.Sprintf(`.[] | select(.event=="labeled" and .label.name==%q) | .created_at`, g.Label)
	out, err := g.Exec(ctx, g.env(), "gh", "api", "--paginate",
		fmt.Sprintf("repos/%s/issues/%d/events", g.slug(), issue.Number), "--jq", filter)
	if err != nil {
		return time.Time{}, err
	}
	last := lastLine(string(out))
	if last == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339, last)
}

func (g *GitHub) PRState(ctx context.Context, prURL string) (string, time.Time, error) {
	out, err := g.Exec(ctx, g.env(), "gh", "pr", "view", prURL, "--json", "state,closedAt,mergedAt",
		"--jq", `[.state, (.mergedAt // .closedAt // "")] | @tsv`)
	if err != nil {
		return "", time.Time{}, err
	}
	state, stamp, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
	if stamp == "" {
		return state, time.Time{}, nil
	}
	at, err := time.Parse(time.RFC3339, stamp)
	return state, at, err
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
