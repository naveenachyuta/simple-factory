package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
)

// uploadEvidence uploads one file as a GitHub attachment and returns its URL. Tests replace it.
var uploadEvidence = uploadUserAttachment

// buildPREvidenceSection builds the Repro recordings and Screenshots sections of a PR body from the
// run's evidence folder (.simple-factory/conversations/<slug>/evidence/). Every file is uploaded
// as a GitHub attachment, so nothing from the pipeline is committed to the repository. A file that
// cannot be uploaded is named in the body, not linked.
func buildPREvidenceSection(repoRoot, evidenceDir string) (string, error) {
	if !dirExists(evidenceDir) {
		return "", nil
	}
	var rec, shots strings.Builder
	for _, label := range []string{"Before", "After"} {
		base := strings.ToLower(label)
		mp4 := filepath.Join(evidenceDir, base+".mp4")
		webm := filepath.Join(evidenceDir, base+".webm")
		gif := filepath.Join(evidenceDir, base+".gif")
		hasMP4 := nonemptyRecording(mp4)
		switch {
		case hasMP4 || fileExists(webm):
			video := mp4
			if !hasMP4 {
				converted, err := convertWebmToMP4(webm)
				if err != nil {
					return "", fmt.Errorf("%s video: %w", base, err)
				}
				video = converted
			}
			// A bare URL on its own line becomes GitHub's inline video player.
			writeAttached(&rec, "Repro recordings", label, repoRoot, video, func(url string) string { return url })
		case fileExists(gif):
			writeAttached(&rec, "Repro recordings", label, repoRoot, gif, func(url string) string { return "![" + base + "](" + url + ")" })
		}
		if png := filepath.Join(evidenceDir, base+".png"); fileExists(png) {
			writeAttached(&shots, "Screenshots", label, repoRoot, png, func(url string) string { return "![" + base + "](" + url + ")" })
		}
	}
	return rec.String() + shots.String(), nil
}

// writeAttached uploads path and adds it under label, starting the section the first time.
func writeAttached(b *strings.Builder, section, label, repoRoot, path string, embed func(url string) string) {
	if b.Len() == 0 {
		fmt.Fprintf(b, "\n## %s\n\n", section)
	}
	url, err := uploadEvidence(repoRoot, path)
	if err != nil {
		fmt.Fprintf(b, "### %s\n\n_`%s` could not be attached (%v). It is in the run's evidence folder on the machine that ran the pipeline._\n\n", label, filepath.Base(path), err)
		return
	}
	fmt.Fprintf(b, "### %s\n\n%s\n\n", label, embed(url))
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func nonemptyRecording(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

func convertWebmToMP4(webmPath string) (string, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return "", fmt.Errorf("ffmpeg not on PATH (needed to convert WebM→MP4 for PR inline playback)")
	}
	mp4Path := strings.TrimSuffix(webmPath, filepath.Ext(webmPath)) + ".mp4"
	// A retry prefers an existing MP4. Keep partial output out of that path
	// until ffmpeg exits successfully, then rename on the same filesystem.
	tmp, err := os.CreateTemp(filepath.Dir(mp4Path), ".convert-*.mp4")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return "", err
	}
	cmd := exec.Command("ffmpeg", "-y", "-i", webmPath,
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-an",
		"-movflags", "+faststart", tmp.Name())
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("ffmpeg convert %s: %w (%s)", webmPath, err, strings.TrimSpace(string(out)))
	}
	if !nonemptyRecording(tmp.Name()) {
		return "", fmt.Errorf("ffmpeg produced no MP4 for %s; check the recording and retry", webmPath)
	}
	if err := os.Rename(tmp.Name(), mp4Path); err != nil {
		return "", err
	}
	return mp4Path, nil
}

// uploadUserAttachment uploads a file the way the GitHub web editor does when a file is dropped
// into a comment, and returns the URL to embed. It needs `gh` to be signed in.
func uploadUserAttachment(repoRoot, filePath string) (string, error) {
	host, err := ghHost(repoRoot)
	if err != nil {
		return "", err
	}
	token, err := ghAuthToken(host)
	if err != nil {
		return "", err
	}
	repoID, err := ghRepoID(repoRoot, host)
	if err != nil {
		return "", err
	}
	return postAttachment(uploadsEndpoint(host), token, repoID, filePath)
}

// postAttachment sends the file to an uploads endpoint and reads the attachment URL from the answer.
func postAttachment(endpoint, token string, repoID int64, filePath string) (string, error) {
	name := filepath.Base(filePath)
	ctype := contentTypeFor(name)
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	q := url.Values{}
	q.Set("name", name)
	q.Set("content_type", ctype)
	q.Set("repository_id", fmt.Sprintf("%d", repoID))
	endpoint += "?" + q.Encode()

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", ctype)

	resp, err := uploadClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("upload to %s: HTTP %d: %s", req.URL.Host, resp.StatusCode, truncate(strings.TrimSpace(string(body)), 200))
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("parse upload response: %w (%s)", err, truncate(string(body), 200))
	}
	if out.URL == "" {
		return "", fmt.Errorf("upload response missing url: %s", truncate(string(body), 200))
	}
	return out.URL, nil
}

func uploadsEndpoint(host string) string {
	host = strings.TrimPrefix(strings.ToLower(host), "https://")
	host = strings.TrimPrefix(host, "http://")
	host = strings.TrimSuffix(host, "/")
	if host == "" || host == "github.com" {
		return "https://uploads.github.com/user-attachments/assets"
	}
	// Enterprise: uploads.<host> (may 301/404 on some GHES versions).
	return "https://uploads." + host + "/user-attachments/assets"
}

func ghHost(repoRoot string) (string, error) {
	if host, _, ok := strings.Cut(originRepo(repoRoot), "/"); ok {
		return host, nil
	}
	cmd := exec.Command("gh", "repo", "view", "--json", "url", "-q", ".url")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err == nil {
		u := strings.TrimSpace(string(out))
		if u != "" {
			if parsed, err := url.Parse(u); err == nil && parsed.Hostname() != "" {
				return parsed.Hostname(), nil
			}
		}
	}
	// Fallback: parse origin.
	remote, err := repoutil.GitOutput(repoRoot, "remote", "get-url", "origin")
	if err != nil {
		return "github.com", nil
	}
	if host, _, _, ok := parseRemote(remote); ok {
		return host, nil
	}
	return "github.com", nil
}

func ghAuthToken(host string) (string, error) {
	out, err := ghCmd("", host, "auth", "token").Output()
	if err != nil {
		return "", fmt.Errorf("gh auth token: %w", err)
	}
	tok := strings.TrimSpace(string(out))
	if tok == "" {
		return "", fmt.Errorf("gh auth token returned empty")
	}
	return tok, nil
}

func ghRepoID(repoRoot, host string) (int64, error) {
	nwo, err := ghRepoNameWithOwner(repoRoot)
	if err != nil {
		return 0, err
	}
	out, err := ghCmd(repoRoot, host, "api", "repos/"+nwo, "-q", ".id").Output()
	if err != nil {
		return 0, fmt.Errorf("gh api repos/%s id: %w", nwo, err)
	}
	var id int64
	if _, err := fmt.Sscanf(strings.TrimSpace(string(out)), "%d", &id); err != nil || id == 0 {
		return 0, fmt.Errorf("parse repo id %q: %w", strings.TrimSpace(string(out)), err)
	}
	return id, nil
}

func ghRepoNameWithOwner(repoRoot string) (string, error) {
	if _, repo, ok := strings.Cut(originRepo(repoRoot), "/"); ok {
		return repo, nil
	}
	cmd := exec.Command("gh", "repo", "view", "--json", "nameWithOwner", "-q", ".nameWithOwner")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err == nil {
		if s := strings.TrimSpace(string(out)); s != "" {
			return s, nil
		}
	}
	remote, err := repoutil.GitOutput(repoRoot, "remote", "get-url", "origin")
	if err != nil {
		return "", fmt.Errorf("resolve repo name: %w", err)
	}
	if _, owner, repo, ok := parseRemote(remote); ok {
		return owner + "/" + repo, nil
	}
	return "", fmt.Errorf("cannot parse origin remote %q", strings.TrimSpace(remote))
}

func contentTypeFor(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	case ".gif":
		return "image/gif"
	case ".png":
		return "image/png"
	default:
		return "application/octet-stream"
	}
}

// uploadClient bounds an evidence upload, so a stalled connection cannot hang `simple-factory pr`.
var uploadClient = &http.Client{Timeout: 2 * time.Minute}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}
