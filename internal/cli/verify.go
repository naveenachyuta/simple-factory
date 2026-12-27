package cli

import (
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/naveenachyuta/simple-factory/internal/state"
)

// tailWriter keeps the last max lines written to it, so a long check run does not fill the record.
// Safe for concurrent writes from stdout and stderr pipes.
type tailWriter struct {
	mu    sync.Mutex
	max   int
	lines []string
	part  string
}

func (t *tailWriter) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.part += string(p)
	for {
		i := strings.IndexByte(t.part, '\n')
		if i < 0 {
			break
		}
		t.lines = append(t.lines, t.part[:i])
		t.part = t.part[i+1:]
	}
	if len(t.lines) > t.max {
		t.lines = t.lines[len(t.lines)-t.max:]
	}
	return len(p), nil
}

// String returns the kept lines, including a last line that had no newline yet.
func (t *tailWriter) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := append([]string(nil), t.lines...)
	if t.part != "" {
		lines = append(lines, t.part)
	}
	return strings.Join(lines, "\n")
}

// syncWriter serializes concurrent writes to an underlying io.Writer.
type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// refuseWaiverWhenAutonomous keeps the waiver for people. An autonomous run has nobody to agree to
// shipping unverified, so it must use the tests fallback instead.
func refuseWaiverWhenAutonomous(run *state.Run) error {
	if run.Meta.Autonomous {
		return fmt.Errorf("--waive-verify needs a person to agree, and this run is autonomous: " +
			"when the local run cannot be made to work, record the tests fallback in verify-fallback.md instead")
	}
	return nil
}
