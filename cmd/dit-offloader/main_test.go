package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ez-cohn/dit-offloader/internal/config"
)

// runCmd runs one command with a settings file in a temporary folder.
func runCmd(t *testing.T, _ string, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	code = run(args, &o, &e)
	return code, o.String(), e.String()
}

func useTempSettings(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "settings", "config")
	t.Setenv("DIT_OFFLOADER_CONFIG", path)
	t.Setenv("DIT_OFFLOADER_STATE", filepath.Join(dir, "state"))
	return path
}

func TestVersion(t *testing.T) {
	if code, out, _ := runCmd(t, "", "--version"); code != 0 || out != "dit-offloader "+Version+"\n" {
		t.Errorf("--version: %d %q", code, out)
	}
}

func TestHelp(t *testing.T) {
	path := useTempSettings(t)
	_, out, _ := runCmd(t, "", "--help")
	if !strings.Contains(out, "dit-offloader init [--print]") || !strings.Contains(out, "Settings file: "+path) {
		t.Errorf("--help: %q", out)
	}
}

func TestInit(t *testing.T) {
	path := useTempSettings(t)
	code, out, _ := runCmd(t, "", "init")
	if code != 0 || !strings.Contains(out, "Created "+path) {
		t.Fatalf("init: %d %q", code, out)
	}
	data, _ := os.ReadFile(path)
	if string(data) != config.Template() {
		t.Error("init did not write the template")
	}
	// A second init must not replace the file.
	os.WriteFile(path, []byte("PROJECT=\"mine\"\n"), 0o644)
	code, _, errOut := runCmd(t, "", "init")
	data, _ = os.ReadFile(path)
	if code != 1 || !strings.Contains(errOut, "already exists") || string(data) != "PROJECT=\"mine\"\n" {
		t.Errorf("second init: %d %q, file now %q", code, errOut, data)
	}
}

func TestInitPrint(t *testing.T) {
	path := useTempSettings(t)
	code, out, _ := runCmd(t, "", "init", "--print")
	if code != 0 || out != config.Template() {
		t.Error("init --print did not print the template")
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("init --print created a settings file")
	}
	code, _, errOut := runCmd(t, "", "init", "--other")
	if code != 1 || errOut != "flag provided but not defined: -other\nusage: dit-offloader init [--print]\n" {
		t.Errorf("init --other: %d %q", code, errOut)
	}
	if code, _, errOut := runCmd(t, "", "init", "extra"); code != 1 || !strings.Contains(errOut, "usage: dit-offloader init [--print]") {
		t.Errorf("init extra: %d %q", code, errOut)
	}
	if code, _, errOut := runCmd(t, "", "init", "--help"); code != 0 || errOut != "usage: dit-offloader init [--print]\n" {
		t.Errorf("init --help: %d %q", code, errOut)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("init --other, extra or --help created a settings file")
	}
}

func TestConfig(t *testing.T) {
	path := useTempSettings(t)
	if code, _, errOut := runCmd(t, "", "config"); code != 1 || !strings.Contains(errOut, "no settings file yet") {
		t.Errorf("config without a file: %d %q", code, errOut)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("# a note\n\nPROJECT=\"Gemes2\"\nDESTINATIONS=(\"offloadDrive\")\n"), 0o644)
	code, out, _ := runCmd(t, "", "config")
	want := "Settings file: " + path + "\nLogs:          " + config.StatePath() + "\nPROJECT=\"Gemes2\"\nDESTINATIONS=(\"offloadDrive\")\n"
	if code != 0 || out != want {
		t.Errorf("config:\n got %q\nwant %q", out, want)
	}
	os.WriteFile(path, []byte("PROJECT=\"Gemes2\"\nHASH_ALGO=\"crc\"\n"), 0o644)
	if code, _, errOut := runCmd(t, "", "config"); code != 1 || !strings.Contains(errOut, "HASH_ALGO must be") {
		t.Errorf("config with a bad value: %d %q", code, errOut)
	}
}

func TestNotYet(t *testing.T) {
	code, _, errOut := runCmd(t, "", "start")
	if code != 1 || !strings.Contains(errOut, `"start" is not in the Go version of dit-offloader yet`) {
		t.Errorf("start: %d %q", code, errOut)
	}
}
