package cli

import (
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
	"github.com/naveenachyuta/simple-factory/internal/state"
	"github.com/naveenachyuta/simple-factory/internal/worktree"
	"github.com/spf13/cobra"
)

var gates = []string{"problem", "plan", "code", "review"}

func repoRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return repoutil.GitRoot(cwd)
}

func resolveRun(slug string) (*state.Run, error) {
	root, err := repoRoot()
	if err != nil {
		return nil, err
	}
	return state.ResolveRun(root, slug, false)
}

// Store the repository name, never the full remote URL (it can include user info).
func originRepo(root string) string {
	remote, err := repoutil.GitOutput(root, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	host, owner, repo, ok := parseRemote(remote)
	if !ok {
		return ""
	}
	return host + "/" + owner + "/" + repo
}

func gateCompletion(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	return gates, cobra.ShellCompDirectiveNoFileComp
}

func slugCompletion(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	root, err := repoRoot()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	slugs, err := state.ListSlugs(root)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, slug := range slugs {
		if toComplete == "" || strings.HasPrefix(slug, toComplete) {
			out = append(out, slug)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func gitRun(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// prBranchName is <user>/simple-factory/<slug> so remotes show who owns the run.
func prBranchName(user, slug string) string {
	user = worktree.SafeSegment(user)
	if user == "" {
		user = "local"
	}
	slug = worktree.SafeSegment(slug)
	if slug == "" {
		slug = "run"
	}
	return user + "/simple-factory/" + slug
}

// ghCmd builds a gh CLI command scoped to dir and host (via GH_HOST when non-empty).
func ghCmd(dir, host string, args ...string) *exec.Cmd {
	cmd := exec.Command("gh", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if host != "" {
		env := make([]string, 0, len(os.Environ())+1)
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "GH_HOST=") {
				env = append(env, kv)
			}
		}
		cmd.Env = append(env, "GH_HOST="+host)
	}
	return cmd
}

// parseRemote splits a git remote URL into host, owner and repository.
// Supports scheme URLs (https://, http://, ssh://, git:// — with optional user/port)
// and SCP-style remotes ([user@]host:owner/repo[.git]).
func parseRemote(remote string) (host, owner, repo string, ok bool) {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return "", "", "", false
	}
	var pathPart string
	if strings.Contains(remote, "://") {
		u, err := url.Parse(remote)
		if err != nil || u.Hostname() == "" {
			return "", "", "", false
		}
		host = u.Hostname()
		pathPart = strings.Trim(u.Path, "/")
	} else {
		if at := strings.IndexByte(remote, '@'); at >= 0 {
			remote = remote[at+1:]
		}
		h, rest, found := strings.Cut(remote, ":")
		if !found || h == "" || strings.Contains(h, "/") {
			return "", "", "", false
		}
		host = h
		pathPart = strings.Trim(rest, "/")
	}
	parts := strings.Split(pathPart, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	owner = parts[0]
	repo = strings.TrimSuffix(parts[1], ".git")
	if repo == "" {
		return "", "", "", false
	}
	return host, owner, repo, true
}

func resolvePRUser(repoRoot string) string {
	host, _ := ghHost(repoRoot)
	if out, err := ghCmd(repoRoot, host, "api", "user", "-q", ".login").Output(); err == nil {
		if u := strings.TrimSpace(string(out)); u != "" {
			return u
		}
	}
	if out, err := repoutil.GitOutput(repoRoot, "config", "user.email"); err == nil {
		email := strings.TrimSpace(out)
		if i := strings.IndexByte(email, '@'); i > 0 {
			return email[:i]
		}
		if email != "" {
			return email
		}
	}
	if out, err := repoutil.GitOutput(repoRoot, "config", "user.name"); err == nil {
		if u := strings.TrimSpace(out); u != "" {
			return u
		}
	}
	return "local"
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
