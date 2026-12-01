package config

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func env(vars map[string]string) func(string) string {
	return func(name string) string { return vars[name] }
}

func mustParse(t *testing.T, text string) Settings {
	t.Helper()
	s, err := Parse(text, env(map[string]string{"HOME": "/Users/tww"}))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return s
}

func TestEmptyFileGivesDefaults(t *testing.T) {
	if got := mustParse(t, ""); !reflect.DeepEqual(got, Defaults()) {
		t.Errorf("empty file: got %+v", got)
	}
}

func TestTemplateGivesDefaults(t *testing.T) {
	want := Defaults()
	want.Destinations = []string{"MyBackupDrive"} // the one value the template fills in
	want.ClipFolders = []string{}
	if got := mustParse(t, Template()); !reflect.DeepEqual(got, want) {
		t.Errorf("template:\n got %+v\nwant %+v", got, want)
	}
}

func TestTemplateDescribesEverySetting(t *testing.T) {
	for _, name := range Names() {
		if !strings.Contains(Template(), "\n# "+name) && !strings.Contains(Template(), " and "+name+":") {
			t.Errorf("the template has no description for %s", name)
		}
	}
}

func TestQuoting(t *testing.T) {
	s := mustParse(t, readTestdata(t, "tricky.config"))
	checks := []struct{ name, got, want string }{
		{"PROJECT", s.Project, "Gemes2"},
		{"DESTINATIONS", strings.Join(s.Destinations, "|"), `offload Drive|media "DIT"|/Users/tww/Backups|/Volumes/RAID 1`},
		{"VIDEO_PATH", s.VideoPath, "{project}-Media/11-Footage/{date}/CAM{cam}"},
		{"REPORT_PATH", s.ReportPath, "/Users/tww/Reports/$pecial"},
		{"TERMINAL_ALERTS", s.TerminalAlerts, "bell title summary"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, c.got, c.want)
		}
	}
	if s.ClipFolders == nil || len(s.ClipFolders) != 0 {
		t.Errorf("CLIP_FOLDERS=(): got %#v, want an empty list", s.ClipFolders)
	}
}

func TestSingleValueForAList(t *testing.T) {
	if s := mustParse(t, `DESTINATIONS="One Drive"`); !reflect.DeepEqual(s.Destinations, []string{"One Drive"}) {
		t.Errorf(`DESTINATIONS="One Drive": got %#v`, s.Destinations)
	}
}

func TestErrorsSayWhichLine(t *testing.T) {
	cases := []struct{ text, want string }{
		{"PROJECT=x\nDESTINATION=(\"a\")", `line 2: DESTINATION is not a dit-offloader setting`},
		{"PROJECT=two words", "line 1: the value for PROJECT has spaces; put it in quotes"},
		{"\n\nPROJECT=\"open", `line 3: a " quote is not closed`},
		{"DESTINATIONS=(\"a\"\n\"b\"", "line 1: the list for DESTINATIONS has no closing )"},
		{`PROJECT="$(whoami)"`, "line 1: $(...) would run a command"},
		{"PROJECT=`whoami`", "line 1: `...` would run a command"},
		{`PROJECT="cost $5"`, `line 1: a $ must be followed by a variable name`},
		{"MIN_DESTINATIONS=two", "line 1: MIN_DESTINATIONS must be a whole number"},
		{`PROJECT=("a" "b")`, "line 1: PROJECT takes a single value, not a list"},
		{`PROJECT="a" extra`, `line 1: the value for PROJECT has spaces`},
		{`PROJECT="a";rm`, `line 1: ";" is not allowed outside quotes`},
		{"just some words", `line 1: expected NAME=value`},
	}
	for _, c := range cases {
		_, err := Parse(c.text, env(nil))
		var pe *ParseError
		if err == nil || !errors.As(err, &pe) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error containing %q", c.text, err, c.want)
		}
	}
}

func TestValueChecks(t *testing.T) {
	cases := []struct{ text, want string }{
		{`VIDEO_MODE="some"`, "VIDEO_MODE must be full or clips"},
		{`HASH_ALGO="crc32"`, "HASH_ALGO must be md5, sha1, sha256, xxh64 or xxh128"},
		{`AUDIO_ROOMTONE="loudest"`, "AUDIO_ROOMTONE must be none, ask, last, first, shortest or a take number"},
		{`DAY_STARTS_AT="5am"`, `DAY_STARTS_AT must be a time as HH:MM`},
		{`TERMINAL_ALERTS="bell sirens"`, "TERMINAL_ALERTS takes bell, title, summary"},
		{`REPORT_FORMAT="pdf"`, "REPORT_FORMAT takes text, html"},
		{"HASH_ALGO=\"xxh128\"\nCHECKSUM_FILE=\"mhl\"", "CHECKSUM_FILE=mhl (classic MHL) only supports HASH_ALGO md5, sha1 or xxh64. For xxh128 use CHECKSUM_FILE=ascmhl"},
		{"HASH_ALGO=\"sha256\"\nCHECKSUM_FILE=\"ascmhl\"", "CHECKSUM_FILE=ascmhl supports HASH_ALGO md5, sha1, xxh64 or xxh128, not sha256"},
		{`CHECKSUM_FILE="pdf"`, "CHECKSUM_FILE must be list, mhl, ascmhl or none"},
		{`AUTO_EJECT="maybe"`, "AUTO_EJECT must be yes or no"},
		{"MIN_DESTINATIONS=0", "MIN_DESTINATIONS must be 1 or more"},
		{`TERMINAL_ALERTS="bell none"`, `TERMINAL_ALERTS cannot have "none" together with other alerts`},
		{`REPORT_FORMAT="html none"`, `REPORT_FORMAT cannot have "none" together with a format`},
	}
	for _, c := range cases {
		if _, err := Parse(c.text, env(nil)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.text, err, c.want)
		}
	}
	for _, ok := range []string{`AUDIO_ROOMTONE="3"`, `REPORT_FORMAT="html text"`, `REPORT_FORMAT="none"`,
		`TERMINAL_ALERTS="none"`, `TERMINAL_ALERTS=""`, "HASH_ALGO=\"xxh64\"\nCHECKSUM_FILE=\"mhl\""} {
		mustParse(t, ok)
	}
}

func TestDayStartsAt(t *testing.T) {
	for _, ok := range []string{"00:00", "05:00", "09:59", "19:30", "20:00", "23:59"} {
		mustParse(t, `DAY_STARTS_AT="`+ok+`"`)
	}
	for _, bad := range []string{"24:00", "25:00", "29:59", "12:60", "5:00", "05:0", "0500", "05:00am", ""} {
		if _, err := Parse(`DAY_STARTS_AT="`+bad+`"`, env(nil)); err == nil ||
			!strings.Contains(err.Error(), "DAY_STARTS_AT must be a time as HH:MM") {
			t.Errorf("DAY_STARTS_AT=%q: got %v, want it refused", bad, err)
		}
	}
}

func TestYesNoHelpers(t *testing.T) {
	helpers := []struct {
		setting string
		ask     func(Settings) bool
	}{
		{"RENAME_CARD", Settings.ShouldRenameCard},
		{"AUDIO_ENABLED", Settings.ShouldLookForAudio},
		{"AUDIO_RENAME", Settings.ShouldRenameAudio},
		{"SOURCE_RECHECK", Settings.ShouldRecheckSource},
		{"KEEP_FILE_INFO", Settings.ShouldKeepFileInfo},
		{"AUTO_EJECT", Settings.ShouldAutoEject},
		{"WATCH_ON_START", Settings.ShouldWatchOnStart},
	}
	for _, h := range helpers {
		if !h.ask(mustParse(t, h.setting+`="yes"`)) {
			t.Errorf(`%s="yes" should give true`, h.setting)
		}
		if h.ask(mustParse(t, h.setting+`="no"`)) {
			t.Errorf(`%s="no" should give false`, h.setting)
		}
	}
	// Every yes/no setting (a default of "yes" or "no") has a helper above.
	d := Defaults()
	for name, f := range d.fields() {
		if p, ok := f.(*string); ok && (*p == "yes" || *p == "no") {
			found := false
			for _, h := range helpers {
				found = found || h.setting == name
			}
			if !found {
				t.Errorf("%s is a yes/no setting without a helper", name)
			}
		}
	}
}

func TestLoad(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "none")); !errors.Is(err, ErrNoFile) {
		t.Errorf("missing file: got %v", err)
	}
	p := filepath.Join(t.TempDir(), "config")
	os.WriteFile(p, []byte("PROJECT=\"x\"\nVIDEO_MODE=\"bad\"\n"), 0o644)
	if _, err := Load(p); err == nil || !strings.Contains(err.Error(), "VIDEO_MODE must be full or clips") {
		t.Errorf("bad value: got %v", err)
	}
	os.WriteFile(p, []byte("PROJECT=\"x\"\r\nDESTINATIONS=(\"a\")\r\n"), 0o644) // Windows line endings
	if s, err := Load(p); err != nil || s.Project != "x" || s.Destinations[0] != "a" {
		t.Errorf("Windows line endings: got %+v, %v", s, err)
	}
}

// TestSameAsBash has bash itself read each sample settings file, the way the bash version
// of dit-offloader does, and checks that Parse reads the same values.
func TestSameAsBash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs bash")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("needs bash")
	}
	home := t.TempDir()
	files := map[string]string{"template": Template()}
	for _, name := range []string{"twwstudio.config", "tricky.config"} {
		files[name] = readTestdata(t, name)
	}
	names := Names()
	sort.Strings(names)
	for label, text := range files {
		p := filepath.Join(t.TempDir(), "config")
		os.WriteFile(p, []byte(text), 0o644)
		// Lists come out with their items separated by \x1f, single values as they are.
		script := `. "$1" || exit 1; shift; for n in "$@"; do eval 'printf "%s\x1f" "${'"$n"'[@]}"'; printf '\n'; done`
		cmd := exec.Command(bash, append([]string{"-c", script, "bash", p}, names...)...)
		cmd.Env = append(os.Environ(), "HOME="+home)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: bash could not read it: %v", label, err)
		}
		got, err := Parse(text, env(map[string]string{"HOME": home}))
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		// Bash fills what the file leaves out from the defaults, as the bash version does.
		lines := strings.Split(strings.TrimSuffix(string(out), "\n"), "\n")
		fields := got.fields()
		for i, name := range names {
			bashVal := strings.TrimSuffix(lines[i], "\x1f")
			if !setInFile(text, name) {
				continue
			}
			var goVal string
			switch p := fields[name].(type) {
			case *string:
				goVal = *p
			case *[]string:
				goVal = strings.Join(*p, "\x1f")
			case *int:
				goVal = strconv.Itoa(*p)
			}
			bashVal = strings.ReplaceAll(bashVal, home, "$HOME")
			goVal = strings.ReplaceAll(goVal, home, "$HOME")
			if bashVal != goVal {
				t.Errorf("%s: %s: bash %q, Go %q", label, name, bashVal, goVal)
			}
		}
	}
}

func setInFile(text, name string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), name+"=") {
			return true
		}
	}
	return false
}

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPaths(t *testing.T) {
	t.Setenv("DIT_OFFLOADER_CONFIG", "/x/config")
	t.Setenv("DIT_OFFLOADER_STATE", "/x/state")
	if FilePath() != "/x/config" || StatePath() != "/x/state" {
		t.Errorf("overrides not used: %s %s", FilePath(), StatePath())
	}
	t.Setenv("DIT_OFFLOADER_CONFIG", "")
	t.Setenv("DIT_OFFLOADER_STATE", "")
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", `C:\Users\tww\AppData\Roaming`)
		if want := `C:\Users\tww\AppData\Roaming\dit-offloader\config`; FilePath() != want {
			t.Errorf("Windows settings path: got %s, want %s", FilePath(), want)
		}
		return
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "/Users/tww")
	if FilePath() != "/Users/tww/.config/dit-offloader/config" {
		t.Errorf("settings path: got %s", FilePath())
	}
	if StatePath() != "/Users/tww/.local/state/dit-offloader" {
		t.Errorf("state path: got %s", StatePath())
	}
}

// TestTemplateSameAsBash keeps template.txt identical to the bash version's template while
// both versions exist.
func TestTemplateSameAsBash(t *testing.T) {
	script := filepath.Join("..", "..", "bin", "dit-offloader")
	bash, err := exec.LookPath("bash")
	if runtime.GOOS == "windows" || err != nil {
		t.Skip("needs bash")
	}
	if _, err := os.Stat(script); err != nil {
		t.Skip("the bash version is not in this checkout")
	}
	out, err := exec.Command(bash, script, "init", "--print").Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != Template() {
		t.Error("template.txt differs from the bash version's template (bin/dit-offloader init --print)")
	}
}
