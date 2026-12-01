// dit-offloader: verified camera and audio card offloads.
//
// This is the Go version, being written to run on macOS, Linux and Windows. It has the
// same commands and options as the bash version (bin/dit-offloader). For now it covers
// init, config, --version and --help; the other commands follow in later steps and,
// until then, say so.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/ez-cohn/dit-offloader/internal/config"
)

// Version is set when a release is built (-ldflags "-X main.Version=0.5.0").
var Version = "0.5.0-dev"

const usage = `dit-offloader %s - verified camera and audio card offloads

  dit-offloader init [--print]            create the settings file (--print: show it instead)
  dit-offloader config                    show the settings in use
  dit-offloader list                      show mounted drives and recognised cards
  dit-offloader start [project] [options] offload every recognised card
                                          (project: from the settings file if not given)
  dit-offloader status [--all] [--watch]  show progress bars and results
  dit-offloader eject <job>               eject a card that passed (e.g. A or AUDIO)
  dit-offloader stop <job>|--all          stop a running offload (e.g. A or AUDIO); the card
                                          stays mounted and is not ejected
  dit-offloader wait                      wait until the running offloads finish, then
                                          show how they ended (exit status 0: all passed)
  dit-offloader clear [--all] [--purge N] clear finished offloads from status
                                          (--all: failed and interrupted ones too;
                                          --purge N: delete records cleared over N days ago)
  dit-offloader report [project] [--day YYYY-MM-DD] [--html]
                                          show the offload report of a project and day
  dit-offloader rehearse [options]        practice run with two small fake cards
                                          (accepts --to, --parallel and --staged)

Options for start:
  --to <drive>       extra destination for this run (drive name or full path); repeatable
  --card <name>      offload only this card
  --cam <id>         camera id for that card, instead of working it out
  --day YYYY-MM-DD   shoot day, if it is not today
  --overnight        also take audio takes dated the day after the shoot day
  --roomtone <which> the take to label RoomTone: none, ask, last, first, shortest or
                     a take number (overrides AUDIO_ROOMTONE in the settings file)
  --parallel         copy to every destination and checksum at the same time
  --staged           copy and checksum one stage after another
                     (both override COPY_MODE in the settings file)
  --watch            show the progress bars once the offloads start (as status --watch)
  --no-watch         just start them and return
                     (both override WATCH_ON_START in the settings file)

Settings file: %s
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run carries out one command and returns the exit status. It writes to out and errOut
// rather than straight to the terminal, so the tests can check what it says.
func run(args []string, out, errOut io.Writer) int {
	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}
	var err error
	switch cmd {
	case "--version", "-v", "version":
		fmt.Fprintf(out, "dit-offloader %s\n", Version)
	case "init":
		err = cmdInit(args[1:], out, errOut)
	case "config":
		err = cmdConfig(out)
	case "list", "start", "status", "eject", "stop", "wait", "clear", "report", "rehearse":
		err = fmt.Errorf("%q is not in the Go version of dit-offloader yet; use the bash version (bin/dit-offloader) for now", cmd)
	default:
		fmt.Fprintf(out, usage, Version, config.FilePath())
	}
	if errors.Is(err, errReported) {
		return 1
	}
	if err != nil {
		fmt.Fprintf(errOut, "ERROR: %s\n", err)
		return 1
	}
	return 0
}

// errReported means the problem has already been printed (by the flag package, for an
// unknown option), so run only sets the exit status.
var errReported = errors.New("already reported")

// newFlags makes the option reader for one command. Options are written --name (Go also
// accepts -name). On a mistake it prints what is wrong and the command's usage line.
func newFlags(command, usageLine string, errOut io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprintln(errOut, "usage: "+usageLine) }
	return fs
}

// parseFlags reads a command's options. --help shows the usage line and is not an error.
func parseFlags(fs *flag.FlagSet, args []string) (helpShown bool, err error) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return true, nil
		}
		return false, errReported
	}
	return false, nil
}

// init: write the described settings file, or with --print show it.
func cmdInit(args []string, out, errOut io.Writer) error {
	const usageLine = "dit-offloader init [--print]"
	fs := newFlags("init", usageLine, errOut)
	printOnly := fs.Bool("print", false, "show the settings file instead of creating it")
	if help, err := parseFlags(fs, args); help || err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return errors.New("usage: " + usageLine)
	}
	if *printOnly {
		_, err := io.WriteString(out, config.Template())
		return err
	}
	path := config.FilePath()
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists; edit it, or delete it to start over. To see every setting described: dit-offloader init --print", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// O_EXCL: never replace a settings file, even one created a moment ago.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(f, config.Template()); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(out, "Created %s\n", path)
	fmt.Fprintln(out, "Open it and set DESTINATIONS, then try: dit-offloader rehearse")
	return nil
}

// config: check the settings, then show where they are and the lines that set them.
func cmdConfig(out io.Writer) error {
	path := config.FilePath()
	if _, err := config.Load(path); err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Settings file: %s\n", path)
	fmt.Fprintf(out, "Logs:          %s\n", config.StatePath())
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		fmt.Fprintln(out, line)
	}
	return nil
}
