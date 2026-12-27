package state

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGatesRecordHasHeaderLinesTheCodeGateReads(t *testing.T) {
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	got := gatesRecord("make check", 2, false, "abc123", "FAIL one\nFAIL two\n", at)
	for _, want := range []string{"mode: gates", "command: make check", "exit: 2", "result: fail", "tree: abc123", "at: 2026-12-07T10:00:00Z", "FAIL two"} {
		if !strings.Contains(got, want) {
			t.Errorf("gates record missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(gatesRecord("make check", 0, true, "", "", at), "tree:") {
		t.Error("an unknown tree must be left out, so the code gate refuses the record")
	}
}

func TestRecordGatesNamesTheCodeAndTheExitCode(t *testing.T) {
	r := runReadyForCode(t, "feature", true)
	runErr := exec.Command("sh", "-c", "exit 3").Run()
	if err := r.RecordGates("make check", runErr, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := r.field(VerifyGatesFile, "exit"); got != "3" {
		t.Errorf("exit = %q, want 3", got)
	}
	if got := r.field(VerifyGatesFile, "tree"); got != checkedTree {
		t.Errorf("tree = %q, want %s", got, checkedTree)
	}

	if err := r.RecordGates("make check", nil, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := r.field(VerifyGatesFile, "result"); got != "pass" {
		t.Errorf("result = %q, want pass", got)
	}
}

func TestRecordGatesStillWritesTheRecordWhenTheCodeCannotBeNamed(t *testing.T) {
	r := runReadyForCode(t, "feature", true)
	codeNowIs(t, "", errors.New("not a git repository"))
	if err := r.RecordGates("make check", nil, "", time.Now()); err == nil || !strings.Contains(err.Error(), "not a git repository") {
		t.Fatalf("expected the reason to be returned, got %v", err)
	}
	data, err := os.ReadFile(r.Path(VerifyGatesFile))
	if err != nil || strings.Contains(string(data), "tree:") {
		t.Fatalf("the record should be written without a tree: %v\n%s", err, data)
	}
	if problems := strings.Join(r.gatesProblems(), "\n"); !strings.Contains(problems, "does not say which code") {
		t.Errorf("the code gate must refuse it, got %q", problems)
	}
}

func TestExitCodeReadsTheProcessResult(t *testing.T) {
	if exitCode(nil) != 0 {
		t.Error("nil error is exit 0")
	}
	err := exec.Command("sh", "-c", "exit 7").Run()
	if got := exitCode(err); got != 7 {
		t.Errorf("exit code = %d, want 7", got)
	}
}
