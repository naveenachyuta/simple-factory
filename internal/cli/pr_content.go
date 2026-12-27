package cli

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/naveenachyuta/simple-factory/internal/state"
)

// prContent is what the PR description says about the change, taken from the run's own artifacts so
// the description is the same story the user approved at the gates.
type prContent struct {
	// Summary is the problem.md Summary section without its Type line.
	Summary string
	// Approach is the plan.md Approach section.
	Approach string
	// Verified holds the verify report bullets (gates, acceptance, demo or repro).
	Verified []string
	// PlannedTests is the plan.md Tests section, used when the run has no verify results.
	PlannedTests string
}

// loadPRContent reads the PR content for a run. Missing artifacts leave the field empty.
func loadPRContent(run *state.Run) prContent {
	read := func(name string) string {
		data, err := os.ReadFile(run.Path(name))
		if err != nil {
			return ""
		}
		return string(data)
	}
	return prContent{
		Summary:      dropTypeLine(markdownSection(read("problem.md"), "summary")),
		Approach:     markdownSection(read("plan.md"), "approach"),
		Verified:     run.VerifyReport(),
		PlannedTests: markdownSection(read("plan.md"), "tests"),
	}
}

// prTitle is the draft PR's title: a Conventional Commits prefix chosen from the problem's Type,
// then the run name. Anything that is not a feature is titled as a fix.
func prTitle(run *state.Run) string {
	prefix := "fix"
	if run.ProblemType() == "feature" {
		prefix = "feat"
	}
	return prefix + ": " + run.Slug
}

var typeLine = regexp.MustCompile(`(?mi)^\s*\*{0,2}type(?:\*{0,2}:|:\*{0,2}).*\n?`)

func dropTypeLine(s string) string {
	return strings.TrimSpace(typeLine.ReplaceAllString(s, ""))
}

var headingLine = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)

// fenceState tracks CommonMark fenced code blocks (``` or ~~~) so `# comments` inside a code
// block are not mistaken for markdown headings.
type fenceState struct {
	char byte // '`' or '~', or 0 when outside a fence
	len  int
}

func (f *fenceState) update(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return f.char != 0
	}
	if f.char == 0 {
		if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			ch := trimmed[0]
			n := 0
			for n < len(trimmed) && trimmed[n] == ch {
				n++
			}
			if n < 3 {
				return false
			}
			// Backtick info strings cannot contain backticks (CommonMark §4.5).
			if ch == '`' && strings.ContainsRune(trimmed[n:], '`') {
				return false
			}
			f.char = ch
			f.len = n
			return true
		}
		return false
	}
	if len(trimmed) >= f.len && trimmed[0] == f.char {
		n := 0
		for n < len(trimmed) && trimmed[n] == f.char {
			n++
		}
		if n >= f.len && strings.Trim(trimmed[n:], " \t\r") == "" {
			f.char = 0
			f.len = 0
		}
	}
	return true
}

// markdownSection returns the text under the first heading whose title equals name (without case),
// up to the next heading of the same or a higher level. It returns "" when there is no such heading.
func markdownSection(md, name string) string {
	var out []string
	var fence fenceState
	level := 0
	for _, line := range strings.Split(md, "\n") {
		if !fence.update(line) {
			if m := headingLine.FindStringSubmatch(line); m != nil {
				if level > 0 && len(m[1]) <= level {
					break
				}
				if level == 0 && strings.EqualFold(strings.TrimSpace(m[2]), name) {
					level = len(m[1])
					continue
				}
			}
		}
		if level > 0 {
			out = append(out, line)
		}
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// description is the text for a "what changed and why" section.
func (c prContent) description() string {
	var parts []string
	if c.Summary != "" {
		parts = append(parts, c.Summary)
	}
	if c.Approach != "" {
		parts = append(parts, "**Approach.** "+c.Approach)
	}
	return strings.Join(parts, "\n\n")
}

// testPlan is the text for a "how was this verified" section. Real results win over the plan.
func (c prContent) testPlan() string {
	if len(c.Verified) > 0 {
		return "- " + strings.Join(c.Verified, "\n- ")
	}
	if c.PlannedTests != "" {
		return "Planned (no verify results were recorded):\n\n" + c.PlannedTests
	}
	return ""
}

type templateSection struct {
	level   int
	heading string // the heading line, empty for the text before the first heading
	body    []string
}

func splitTemplate(tmpl string) []templateSection {
	secs := []templateSection{{}}
	var fence fenceState
	for _, line := range strings.Split(strings.TrimRight(tmpl, "\n"), "\n") {
		if !fence.update(line) {
			if m := headingLine.FindStringSubmatch(line); m != nil {
				secs = append(secs, templateSection{level: len(m[1]), heading: line})
				continue
			}
		}
		last := &secs[len(secs)-1]
		last.body = append(last.body, line)
	}
	return secs
}

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// sectionKind says what a template heading asks for: "describe", "test", or "" when unknown.
func sectionKind(heading string) string {
	h := strings.ToLower(heading)
	switch {
	case strings.Contains(h, "test"), strings.Contains(h, "verif"), strings.Contains(h, "validat"):
		return "test"
	case strings.Contains(h, "description"), strings.Contains(h, "summary"), strings.Contains(h, "what"),
		strings.Contains(h, "why"), strings.Contains(h, "overview"), strings.Contains(h, "change"):
		return "describe"
	}
	return ""
}

// fillPRTemplate puts content into the template sections that have only a comment (or nothing)
// under their heading. Sections the author already filled are kept. It returns an error when a
// section it should fill has no content to fill it with, so a PR is never opened with an empty
// "Change Description". Sections it does not recognise are listed in unfilled and left alone.
func fillPRTemplate(tmpl string, c prContent) (filled string, unfilled []string, err error) {
	secs := splitTemplate(tmpl)
	var missing []string
	filledTests := false
	for i := range secs {
		s := &secs[i]
		if s.heading == "" || strings.TrimSpace(htmlComment.ReplaceAllString(strings.Join(s.body, "\n"), "")) != "" {
			continue
		}
		if i+1 < len(secs) && secs[i+1].level > s.level {
			continue // a parent heading; its children carry the text
		}
		title := strings.TrimSpace(strings.TrimLeft(s.heading, "# "))
		var text string
		switch sectionKind(title) {
		case "describe":
			text = c.description()
		case "test":
			text = c.testPlan()
			filledTests = true
		default:
			unfilled = append(unfilled, title)
			continue
		}
		if text == "" {
			missing = append(missing, title)
			continue
		}
		s.body = []string{"", text, ""}
	}
	if len(missing) > 0 {
		return "", unfilled, fmt.Errorf("PR template section(s) %s would be empty: write problem.md Summary, plan.md Approach and the verify results first", strings.Join(quoteAll(missing), ", "))
	}
	var b strings.Builder
	for _, s := range secs {
		if s.heading != "" {
			b.WriteString(s.heading + "\n")
		}
		if len(s.body) > 0 {
			b.WriteString(strings.Join(s.body, "\n") + "\n")
		}
	}
	// A checklist or pre-filled test section must not hide the actual gate
	// results, including waivers and fallback verification.
	if !filledTests && len(c.Verified) > 0 {
		b.WriteString("\n## Verification\n\n" + c.testPlan() + "\n")
	}
	return strings.TrimRight(b.String(), "\n") + "\n", unfilled, nil
}

func quoteAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}
