package eval

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	mdHeadingLine = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	mdTypeField   = regexp.MustCompile(`(?im)^[ \t*-]*type\*{0,2}:\*{0,2}(.*)$`)
	mdSkillsRead  = regexp.MustCompile(`(?im)^[ \t*-]*skills[ \t]+read\*{0,2}:\*{0,2}[ \t]*[^*\s]`)
)

// requiredSubstrings reports whether every non-empty, non-comment line in
// keywordsPath appears in text (case-insensitive). Missing keywords file → false.
func keywordsPresent(text, keywordsPath string) bool {
	data, err := os.ReadFile(keywordsPath)
	if err != nil {
		return false
	}
	lower := strings.ToLower(text)
	for _, line := range strings.Split(string(data), "\n") {
		kw := strings.TrimSpace(line)
		if kw == "" || strings.HasPrefix(kw, "#") {
			continue
		}
		if !strings.Contains(lower, strings.ToLower(kw)) {
			return false
		}
	}
	return true
}

// markdownSections splits a markdown document into a map of lowercase heading title → trimmed body,
// ignoring headings inside CommonMark fenced code blocks (``` or ~~~). Each heading's body runs
// until the next heading of the same or higher level.
func markdownSections(md string) map[string]string {
	type openSec struct {
		title string
		level int
		lines []string
	}
	secs := map[string]string{}
	var stack []openSec
	flush := func(toLevel int) {
		for len(stack) > 0 && stack[len(stack)-1].level >= toLevel {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if _, exists := secs[top.title]; exists {
				// A repeated required heading is ambiguous (e.g. conflicting verdicts).
				secs[top.title] = ""
				continue
			}
			secs[top.title] = strings.TrimSpace(strings.Join(top.lines, "\n"))
		}
	}

	var fenceChar byte
	fenceLen := 0
	for _, line := range strings.Split(md, "\n") {
		inFence := updateFence(line, &fenceChar, &fenceLen)
		if !inFence {
			if m := mdHeadingLine.FindStringSubmatch(line); m != nil {
				lvl := len(m[1])
				title := strings.ToLower(strings.TrimSpace(m[2]))
				flush(lvl)
				stack = append(stack, openSec{title: title, level: lvl})
				continue
			}
		}
		for i := range stack {
			stack[i].lines = append(stack[i].lines, line)
		}
	}
	flush(0)
	return secs
}

func updateFence(line string, ch *byte, n *int) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return *ch != 0
	}
	if *ch == 0 {
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			c := trimmed[0]
			k := 0
			for k < len(trimmed) && trimmed[k] == c {
				k++
			}
			if c == '`' && strings.ContainsRune(trimmed[k:], '`') {
				return false
			}
			*ch = c
			*n = k
			return true
		}
		return false
	}
	if len(trimmed) >= *n && trimmed[0] == *ch {
		k := 0
		for k < len(trimmed) && trimmed[k] == *ch {
			k++
		}
		if k >= *n && strings.Trim(trimmed[k:], " \t\r") == "" {
			*ch = 0
			*n = 0
		}
	}
	return true
}

func hasNonEmptySection(secs map[string]string, title string) bool {
	return strings.TrimSpace(secs[strings.ToLower(title)]) != ""
}

// A summary needs exactly one type and actual prose. The intake reference
// allows it to explain the outcome without a separate Details checklist.
func problemStructure(text string) bool {
	secs := markdownSections(text)
	summary := secs["summary"]
	fields := mdTypeField.FindAllStringSubmatch(summary, -1)
	if len(fields) != 1 || strings.TrimSpace(mdTypeField.ReplaceAllString(summary, "")) == "" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(fields[0][1])) {
	case "bug", "feature", "learn", "`bug`", "`feature`", "`learn`":
	default:
		return false
	}
	details, present := secs["details"]
	return !present || details != ""
}

// planStructure checks the brief plan sections ship work must include, each with a real body.
func planStructure(text string) bool {
	secs := markdownSections(text)
	for _, h := range []string{"approach", "steps", "tests", "out of scope"} {
		if !hasNonEmptySection(secs, h) {
			return false
		}
	}
	return true
}

// Both verdicts in the review brief are valid structure, but only approval
// completes a positive fixture.
func reviewStructure(text string) bool {
	return reviewVerdict(text) != ""
}

func reviewVerdict(text string) string {
	secs := markdownSections(text)
	if !hasNonEmptySection(secs, "must-fix") || !hasNonEmptySection(secs, "nits") {
		return ""
	}
	switch secs["verdict"] {
	case "approve", "`approve`":
		return "approve"
	case "request_changes", "`request_changes`":
		return "request_changes"
	default:
		return ""
	}
}

// standardsStructure checks the implement gate artifact shape:
// non-empty ## Standards check heading with a populated `skills read:` line.
func standardsStructure(text string) bool {
	secs := markdownSections(text)
	body := secs["standards check"]
	return body != "" && mdSkillsRead.MatchString(body)
}

// mustMentionInTree is true when every keyword in must_mention.txt appears in
// some regular file under workDir (typically after the implement overlay).
// Missing must_mention.txt → true (optional check).
func mustMentionInTree(workDir, mustMentionPath string) bool {
	data, err := os.ReadFile(mustMentionPath)
	if err != nil {
		return os.IsNotExist(err)
	}
	var kws []string
	for _, line := range strings.Split(string(data), "\n") {
		kw := strings.TrimSpace(line)
		if kw == "" || strings.HasPrefix(kw, "#") {
			continue
		}
		kws = append(kws, kw)
	}
	if len(kws) == 0 {
		return true
	}
	corpus, paths, err := readTreeCorpus(workDir)
	if err != nil {
		return false
	}
	lower := strings.ToLower(corpus + "\n" + paths)
	for _, kw := range kws {
		if !strings.Contains(lower, strings.ToLower(kw)) {
			return false
		}
	}
	return true
}

func readTreeCorpus(root string) (corpus string, paths string, err error) {
	var body, names strings.Builder
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Skip VCS / pipeline link dirs; never follow symlinks (worktree .simple-factory).
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".simple-factory":
				return filepath.SkipDir
			default:
				return nil
			}
		}
		// Git worktrees use a .git *file*; skip it as content.
		if d.Name() == ".git" {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr == nil {
			names.WriteString(rel)
			names.WriteByte('\n')
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		body.Write(data)
		body.WriteByte('\n')
		return nil
	})
	return body.String(), names.String(), err
}

// scorePass combines check results with optional expected failures.
// Checks listed in expectFail must be false; all others must be true.
func scorePass(checks map[string]bool, expectFail []string) bool {
	failWanted := map[string]bool{}
	for _, c := range expectFail {
		failWanted[c] = true
	}
	for name, ok := range checks {
		if failWanted[name] {
			if ok {
				return false
			}
			continue
		}
		if !ok {
			return false
		}
	}
	for _, c := range expectFail {
		if _, exists := checks[c]; !exists {
			return false
		}
	}
	return true
}
