package load

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/naveenachyuta/simple-factory/assets"
)

func TestMissingConfigFileGivesTheDefaults(t *testing.T) {
	if got := mustConfig(t, t.TempDir()); !reflect.DeepEqual(got, DefaultConfig()) {
		t.Errorf("got %+v", got)
	}
}

func TestShippedTemplateReadsAsTheDefaults(t *testing.T) {
	data, err := fs.ReadFile(assets.Templates, "templates/config.toml")
	if err != nil {
		t.Fatal(err)
	}
	got := mustConfig(t, writeConfig(t, string(data)))
	if !reflect.DeepEqual(got, DefaultConfig()) {
		t.Errorf("the template and the built-in defaults must say the same thing\ngot  %+v\nwant %+v", got, DefaultConfig())
	}
}

func TestCheckCommandIgnoresATrailingComment(t *testing.T) {
	root := writeConfig(t, "check_command = \"npm run check -- --tag '#1'\"   # runs lint and tests\n\n[lanes]\nverify = true\n")
	if got, want := mustConfig(t, root).CheckCommand, "npm run check -- --tag '#1'"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCheckCommandIsATopLevelKey(t *testing.T) {
	root := writeConfig(t, "[watch]\ncheck_command = \"y\"\n")
	cfg := mustConfig(t, root)
	if cfg.CheckCommand != DefaultCheckCommand {
		t.Errorf("a check_command inside a section is a different key: got %q", cfg.CheckCommand)
	}
	if !reflect.DeepEqual(cfg.Unknown, []string{"watch.check_command"}) {
		t.Errorf("it should be listed as unknown so doctor can say so, got %v", cfg.Unknown)
	}
}

func TestSectionsAreReadTogether(t *testing.T) {
	root := writeConfig(t, `
[lanes] # switches
autonomous = true	# tab before the comment
worktree = false

[skills]
review = 'my-code-reviewer' # ours
plan = ""

[standards]
testing = "house-testing"

[watch]
allowed_tools = [
  "Bash",   # arrays may span lines
  "Read",
]

[verify]
record = false
`)
	cfg := mustConfig(t, root)
	if l := cfg.Lanes; !l.Autonomous || l.Worktree || !l.Verify {
		t.Errorf("lanes: got %+v", l)
	}
	if p := cfg.Skills; p.Review != "my-code-reviewer" || p.Plan != DefaultPlan {
		t.Errorf("skills (an empty name keeps the default): got %+v", p)
	}
	if s := cfg.Standards; s.Testing != "house-testing" || s.Principles != DefaultPrinciples {
		t.Errorf("standards: got %+v", s)
	}
	if got := cfg.Watch.AllowedTools; !reflect.DeepEqual(got, []string{"Bash", "Read"}) {
		t.Errorf("watch.allowed_tools: got %v", got)
	}
	if len(cfg.Unknown) != 0 {
		t.Errorf("verify.record belongs to the verify skill and is not unknown: %v", cfg.Unknown)
	}
}

func TestMisspelledKeyIsListedAsUnknown(t *testing.T) {
	root := writeConfig(t, "[lanes]\nautonomus = true\n")
	cfg := mustConfig(t, root)
	if cfg.Lanes.Autonomous {
		t.Error("a misspelled key must not switch anything on")
	}
	if !reflect.DeepEqual(cfg.Unknown, []string{"lanes.autonomus"}) {
		t.Errorf("got %v", cfg.Unknown)
	}
}

func TestBrokenConfigIsAnErrorThatNamesTheLine(t *testing.T) {
	cases := map[string]string{
		"not valid TOML":    "[lanes]\nverify = true\nautonomous = maybe\n",
		"wrong type":        "[lanes]\nverify = true\nautonomous = \"yes\"\n",
		"unclosed section":  "[lanes\nverify = true\n",
		"a list for a name": "[skills]\nreview = [\"a\"]\n",
	}
	for name, body := range cases {
		root := writeConfig(t, body)
		cfg, err := ReadConfig(root)
		if err == nil {
			t.Errorf("%s: expected an error, got %+v", name, cfg)
			continue
		}
		if !strings.Contains(err.Error(), filepath.Join(".simple-factory", ConfigFile)) {
			t.Errorf("%s: the error should name the file: %v", name, err)
		}
	}
	_, err := ReadConfig(writeConfig(t, "[lanes]\nverify = true\nautonomous = maybe\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Errorf("the error should name line 3, got: %v", err)
	}
}

func TestDoctorReportsABrokenConfig(t *testing.T) {
	root := initGitRepo(t)
	if _, err := Load(root, Options{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ConfigPath(root), []byte("[lanes]\nverify = perhaps\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err := Doctor(root, &out)
	if err == nil || !strings.Contains(err.Error(), ConfigFile) {
		t.Fatalf("doctor should fail and name config.toml, got %v", err)
	}
}

func TestDoctorWarnsAboutUnknownKeys(t *testing.T) {
	if _, err := exec.LookPath("gh"); err != nil {
		t.Skip("doctor needs gh on PATH")
	}
	root := initGitRepo(t)
	if _, err := Load(root, Options{}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(ConfigPath(root), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n[lanes2]\nverify = true\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := Doctor(root, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "lanes2.verify") {
		t.Errorf("doctor should point at the unknown key:\n%s", out.String())
	}
}

func TestVerifySwitchesThatNoLongerExistAreListedAsUnknown(t *testing.T) {
	cfg := mustConfig(t, writeConfig(t, "[verify]\nrepro = false\ngates = false\nrecord = true\n"))
	if !reflect.DeepEqual(cfg.Unknown, []string{"verify.gates", "verify.repro"}) {
		t.Errorf("got %v", cfg.Unknown)
	}
	for _, key := range cfg.Unknown {
		if _, ok := RetiredKeys[key]; !ok {
			t.Errorf("%s should carry a reason doctor can show", key)
		}
	}
}
