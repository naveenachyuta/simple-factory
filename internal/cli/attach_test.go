package cli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/internal/repoutil"
)

// stubUpload makes uploads succeed with a URL named after the file, except for names in fail.
func stubUpload(t *testing.T, fail ...string) *[]string {
	t.Helper()
	var seen []string
	old := uploadEvidence
	uploadEvidence = func(_, path string) (string, error) {
		name := filepath.Base(path)
		seen = append(seen, name)
		for _, f := range fail {
			if f == name {
				return "", errors.New("HTTP 403")
			}
		}
		return "https://github.com/user-attachments/assets/" + name, nil
	}
	t.Cleanup(func() { uploadEvidence = old })
	return &seen
}

func writeEvidence(t *testing.T, names ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "evidence")
	for _, n := range names {
		mustWrite(t, filepath.Join(dir, n), "x")
	}
	return dir
}

func TestEvidenceIsAttachedFromTheRunFolderNotCommitted(t *testing.T) {
	seen := stubUpload(t)
	dir := writeEvidence(t, "before.gif", "after.gif", "after.mp4", "before.png", "after.png")
	body, err := buildPREvidenceSection(t.TempDir(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"## Repro recordings", "![before](https://github.com/user-attachments/assets/before.gif)",
		"\nhttps://github.com/user-attachments/assets/after.mp4\n",
		"## Screenshots", "![before](https://github.com/user-attachments/assets/before.png)",
		"![after](https://github.com/user-attachments/assets/after.png)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in:\n%s", want, body)
		}
	}
	if strings.Contains(body, "pipeline-evidence") || strings.Contains(strings.Join(*seen, ","), "after.gif") {
		t.Errorf("an MP4 should win over its GIF and nothing should point at committed files: uploaded %v\n%s", *seen, body)
	}
}

func TestEvidenceThatCannotBeUploadedIsNamedNotLinked(t *testing.T) {
	stubUpload(t, "after.png")
	body, err := buildPREvidenceSection(t.TempDir(), writeEvidence(t, "after.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "`after.png` could not be attached (HTTP 403)") || strings.Contains(body, "](") {
		t.Errorf("body = %s", body)
	}
	if body, _ := buildPREvidenceSection(t.TempDir(), filepath.Join(t.TempDir(), "none")); body != "" {
		t.Errorf("no evidence folder should add nothing, got %q", body)
	}
}

func TestCommittedEvidenceFindsPipelineFilesOnTheBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	runGit(t, root, "init")
	runGit(t, root, "config", "user.email", "t@example.com")
	runGit(t, root, "config", "user.name", "t")
	mustWrite(t, filepath.Join(root, "app.js"), "1\n")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-m", "base")
	base, _ := repoutil.GitOutput(root, "rev-parse", "HEAD")
	mustWrite(t, filepath.Join(root, "app.js"), "2\n")
	runGit(t, root, "commit", "-am", "change")
	if got, err := repoutil.CommittedArtifacts(root, base, "HEAD"); err != nil || len(got) != 0 {
		t.Errorf("a clean branch should pass, got %v: %v", got, err)
	}
	mustWrite(t, filepath.Join(root, "pipeline-evidence", "s", "after.png"), "x")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-m", "evidence")
	runGit(t, root, "rm", "-r", "pipeline-evidence")
	runGit(t, root, "commit", "-m", "remove recording")
	if got, err := repoutil.CommittedArtifacts(root, base, "HEAD"); err != nil || len(got) != 1 || got[0] != "pipeline-evidence/s/after.png" {
		t.Errorf("committed evidence = %v: %v", got, err)
	}
	for _, dir := range []string{".coding-pipeline", ".simple-factory"} {
		path := dir + "/conversations/s/evidence/after.png"
		mustWrite(t, filepath.Join(root, path), "x")
		runGit(t, root, "add", "-f", path)
		runGit(t, root, "commit", "-m", "recording")
		if got, err := repoutil.CommittedArtifacts(root, "HEAD^", "HEAD"); err != nil || len(got) != 1 || got[0] != path {
			t.Errorf("expected %s, got %v: %v", path, got, err)
		}
	}
	if _, err := repoutil.CommittedArtifacts(root, "absent", "HEAD"); err == nil {
		t.Fatal("an unreadable base must not look clean")
	}
}

func TestContentTypeFor(t *testing.T) {
	if got := contentTypeFor("x.mp4"); got != "video/mp4" {
		t.Fatalf("mp4: %s", got)
	}
	if got := contentTypeFor("x.webm"); got != "video/webm" {
		t.Fatalf("webm: %s", got)
	}
}

func TestUploadsEndpoint(t *testing.T) {
	if got := uploadsEndpoint("github.com"); got != "https://uploads.github.com/user-attachments/assets" {
		t.Fatalf("github.com: %s", got)
	}
	if got := uploadsEndpoint("ghe.example.com"); !strings.Contains(got, "uploads.ghe.example.com") {
		t.Fatalf("enterprise: %s", got)
	}
}

func TestConvertWebmToMP4(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	webm := filepath.Join(dir, "clip.webm")
	gen := exec.Command("ffmpeg", "-y", "-f", "lavfi", "-i", "color=c=red:s=32x32:d=0.2",
		"-c:v", "libvpx", "-an", webm)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot generate webm fixture: %v (%s)", err, out)
	}
	mp4, err := convertWebmToMP4(webm)
	if err != nil {
		t.Fatal(err)
	}
	if !fileExists(mp4) {
		t.Fatalf("missing %s", mp4)
	}
}

func TestFailedConversionsNeverPublishPartialMP4sAndCanBeRetried(t *testing.T) {
	bin := t.TempDir()
	const script = `#!/bin/sh
for last do :; done
case "$CONVERSION" in
  partial) echo partial > "$last"; exit 1 ;;
  empty) exit 0 ;;
  complete) echo complete > "$last" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "ffmpeg"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	seen := stubUpload(t)
	dir := writeEvidence(t, "before.webm")
	for _, mode := range []string{"partial", "empty"} {
		t.Setenv("CONVERSION", mode)
		if _, err := buildPREvidenceSection(bin, dir); err == nil {
			t.Errorf("%s conversion should fail", mode)
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 || files[0].Name() != "before.webm" || len(*seen) != 0 {
			t.Fatalf("failed conversion left files %v or uploaded %v: %v", files, *seen, err)
		}
	}
	t.Setenv("CONVERSION", "complete")
	// Even a zero-byte file left by older versions must not win over a retry.
	mp4 := filepath.Join(dir, "before.mp4")
	mustWrite(t, mp4, "")
	if _, err := buildPREvidenceSection(bin, dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(mp4)
	if err != nil || string(data) != "complete\n" || strings.Join(*seen, ",") != "before.mp4" {
		t.Fatalf("retry output %q, uploads %v: %v", data, *seen, err)
	}
}
