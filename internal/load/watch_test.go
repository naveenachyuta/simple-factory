package load

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".simple-factory")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// mustConfig reads the config of root and fails the test when it cannot be read.
func mustConfig(t *testing.T, root string) Config {
	t.Helper()
	cfg, err := ReadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestReadWatchKeepsDefaultsWhenThereIsNoSection(t *testing.T) {
	if got := mustConfig(t, t.TempDir()).Watch; !reflect.DeepEqual(got, DefaultWatch()) {
		t.Errorf("no config file should give the defaults, got %+v", got)
	}
	root := writeConfig(t, "[lanes]\nverify = true\n")
	if got := mustConfig(t, root).Watch; !reflect.DeepEqual(got, DefaultWatch()) {
		t.Errorf("no [watch] section should give the defaults, got %+v", got)
	}
}

func TestReadWatchReadsEveryKey(t *testing.T) {
	root := writeConfig(t, `
[lanes]
label = "not-this-one"

[watch]
label = "bot"            # the trigger
interval = "30s"
agent = "cursor"
agent_bin = "/opt/cursor/cursor-agent"
agent_args = ["-p", "{prompt}", "--force, really"]
allowed_tools = ["Bash(git:*)", "Edit"]
budget_usd = 2.5
timeout = "90m"
attempts = 3
issue_limit = 200
add_dirs = ["/srv/worktrees"]

[verify]
record = true
`)
	want := Watch{
		Label: "bot", Interval: 30 * time.Second, Agent: "cursor", AgentBin: "/opt/cursor/cursor-agent",
		AgentArgs:    []string{"-p", "{prompt}", "--force, really"},
		AllowedTools: []string{"Bash(git:*)", "Edit"}, BudgetUSD: 2.5, Timeout: 90 * time.Minute, Attempts: 3,
		IssueLimit: 200, AddDirs: []string{"/srv/worktrees"},
	}
	if got := mustConfig(t, root).Watch; !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadConfigRefusesWatchValuesItCannotUse(t *testing.T) {
	cases := map[string]string{
		`interval = "soon"`: "interval",
		`interval = "0s"`:   "interval",
		`timeout = "-5m"`:   "timeout",
		`budget_usd = -1`:   "budget_usd",
		`budget_usd = nan`:  "budget_usd",
		`budget_usd = inf`:  "budget_usd",
		`attempts = 0`:      "attempts",
		`issue_limit = 0`:   "issue_limit",
	}
	for line, key := range cases {
		root := writeConfig(t, "[watch]\n"+line+"\n")
		_, err := ReadConfig(root)
		if err == nil {
			t.Errorf("%s should be refused", line)
			continue
		}
		if !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), ConfigFile) {
			t.Errorf("%s: the error should name the file and the key, got: %v", line, err)
		}
	}
}

func TestWatchTimeoutOfZeroMeansNoLimit(t *testing.T) {
	root := writeConfig(t, "[watch]\ntimeout = \"0s\"\nbudget_usd = 0\n")
	w := mustConfig(t, root).Watch
	if w.Timeout != 0 || w.BudgetUSD != 0 {
		t.Errorf("got timeout %v budget %v, want both zero", w.Timeout, w.BudgetUSD)
	}
}
