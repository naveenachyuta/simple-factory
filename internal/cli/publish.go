package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/state"
)

// Always address the same repository for comparison, recovery and creation,
// even when gh has a different default repository or host.
type prTarget struct {
	dir, host, repo string
}

func targetFor(run *state.Run) (prTarget, error) {
	dir := run.WorkDir()
	target := originRepo(dir)
	if run.Meta.TargetRepo != "" && !strings.EqualFold(run.Meta.TargetRepo, target) {
		return prTarget{}, fmt.Errorf("origin changed since start; restore origin for %s before publishing", run.Meta.TargetRepo)
	}
	host, repo, ok := strings.Cut(target, "/")
	if !ok {
		return prTarget{}, fmt.Errorf("pr needs a GitHub origin remote; set origin to the reviewed repository")
	}
	if run.Meta.BaseBranch == "" || run.Meta.BaseRef == "" {
		return prTarget{}, fmt.Errorf("no recorded base branch: start a new run from a named branch with a commit")
	}
	return prTarget{dir, host, repo}, nil
}

func (t prTarget) gh(args ...string) (string, error) {
	out, err := ghCmd(t.dir, t.host, args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("gh %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("gh %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

// The remote base may have advanced, but it must contain the run's starting
// commit. Otherwise a PR could include unrelated commits from before intake.
func (t prTarget) checkBase(m state.Meta) error {
	endpoint := "repos/" + t.repo + "/compare/" + m.BaseRef + "..." + url.PathEscape(m.BaseBranch)
	base, err := t.gh("api", endpoint, "--jq", ".merge_base_commit.sha")
	if err != nil {
		return fmt.Errorf("verify remote base %s (start from a published branch): %w", m.BaseBranch, err)
	}
	if base != m.BaseRef {
		return fmt.Errorf("remote base %s does not contain %s; start a new run from the published base", m.BaseBranch, m.BaseRef)
	}
	return nil
}

// Recover the narrow crash window between GitHub accepting pr create and
// MarkPR saving the URL. Never adopt a different commit or a fork's PR.
func recoverPublication(run *state.Run) (string, error) {
	m := run.Meta
	if m.Status == state.PROpened {
		return m.PRURL, nil
	}
	if m.Status != state.ReviewApproved || !m.PublishPending {
		return "", nil
	}
	t, err := targetFor(run)
	if err != nil {
		return "", err
	}
	out, err := t.gh("pr", "list", "--repo", t.repo, "--head", m.Branch, "--base", m.BaseBranch,
		"--state", "all", "--json", "url,headRefOid,isCrossRepository")
	if err != nil {
		return "", err
	}
	var prs []struct {
		URL, HeadRefOid   string
		IsCrossRepository bool
	}
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return "", fmt.Errorf("read matching PRs: %w", err)
	}
	for _, pr := range prs {
		if pr.IsCrossRepository {
			continue
		}
		if pr.HeadRefOid != m.PublishedSHA || pr.URL == "" {
			return "", fmt.Errorf("existing PR for %s does not match the published commit; inspect it before retrying", m.Branch)
		}
		return pr.URL, run.MarkPR(pr.URL, m.Branch)
	}
	return "", nil
}

func (t prTarget) create(run *state.Run, body string) (string, error) {
	link, err := t.gh("pr", "create", "--repo", t.repo, "--base", run.Meta.BaseBranch,
		"--head", run.Meta.Branch, "--draft", "--title", prTitle(run), "--body", body)
	if err != nil {
		return "", fmt.Errorf("create draft PR: %w", err)
	}
	if link == "" {
		return "", fmt.Errorf("gh pr create returned no URL; retry `simple-factory pr %s` to reconcile", run.Slug)
	}
	return link, nil
}
