// Package config reads, checks and describes dit-offloader's settings file.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Settings are the values from the settings file. Every field has the same default as
// in the bash version of dit-offloader (see Defaults); the settings file overrides them.
type Settings struct {
	Project         string
	Destinations    []string
	MinDestinations int

	VideoPath   string
	AudioPath   string
	DateFormat  string
	ShootDay    string
	DayStartsAt string
	DayCheck    string

	VideoMode       string
	VideoExtensions string
	ClipFolders     []string
	CameraMarkers   []string
	CamSource       string
	RenameCard      string

	AudioEnabled    string
	AudioTakeSuffix string
	AudioTakes      string
	AudioRename     string
	AudioName       string
	AudioTakeLabel  string
	AudioRoomtone   string
	AudioTracks     string

	CopyMode       string
	SourceRecheck  string
	KeepFileInfo   string
	HashAlgo       string
	ChecksumFile   string
	AutoEject      string
	WatchOnStart   string
	TerminalAlerts string
	ReportFormat   string
	ReportPath     string
}

// Defaults returns the settings used when the settings file does not set them.
func Defaults() Settings {
	return Settings{
		MinDestinations: 2,
		VideoPath:       "{project}/Footage/{date}/CAM{cam}",
		AudioPath:       "{project}/Audio/{date}",
		DateFormat:      "%Y-%m-%d",
		ShootDay:        "today",
		DayStartsAt:     "05:00",
		DayCheck:        "warn",
		VideoMode:       "full",
		VideoExtensions: "mxf mp4 mov braw r3d crm mts",
		CameraMarkers: []string{"XDROOT/Clip", "PRIVATE/M4ROOT/CLIP", "CONTENTS/CLIPS001",
			"CONTENTS/VIDEO", "PRIVATE/AVCHD", "DCIM"},
		CamSource:       "filename",
		RenameCard:      "no",
		AudioEnabled:    "yes",
		AudioTakeSuffix: ".TAKE",
		AudioTakes:      "day",
		AudioRename:     "no",
		AudioName:       "{date}-{project}-{take}-{track}",
		AudioTakeLabel:  "Tk%02d",
		AudioRoomtone:   "none",
		CopyMode:        "staged",
		SourceRecheck:   "no",
		KeepFileInfo:    "yes",
		HashAlgo:        "md5",
		ChecksumFile:    "list",
		AutoEject:       "yes",
		WatchOnStart:    "no",
		TerminalAlerts:  "summary",
		ReportFormat:    "none",
		ReportPath:      "{project}/Reports",
	}
}

// fields maps each setting's name in the file to the field it fills: a *string, a
// *[]string (a list) or an *int.
func (s *Settings) fields() map[string]any {
	return map[string]any{
		"PROJECT":           &s.Project,
		"DESTINATIONS":      &s.Destinations,
		"MIN_DESTINATIONS":  &s.MinDestinations,
		"VIDEO_PATH":        &s.VideoPath,
		"AUDIO_PATH":        &s.AudioPath,
		"DATE_FORMAT":       &s.DateFormat,
		"SHOOT_DAY":         &s.ShootDay,
		"DAY_STARTS_AT":     &s.DayStartsAt,
		"DAY_CHECK":         &s.DayCheck,
		"VIDEO_MODE":        &s.VideoMode,
		"VIDEO_EXTENSIONS":  &s.VideoExtensions,
		"CLIP_FOLDERS":      &s.ClipFolders,
		"CAMERA_MARKERS":    &s.CameraMarkers,
		"CAM_SOURCE":        &s.CamSource,
		"RENAME_CARD":       &s.RenameCard,
		"AUDIO_ENABLED":     &s.AudioEnabled,
		"AUDIO_TAKE_SUFFIX": &s.AudioTakeSuffix,
		"AUDIO_TAKES":       &s.AudioTakes,
		"AUDIO_RENAME":      &s.AudioRename,
		"AUDIO_NAME":        &s.AudioName,
		"AUDIO_TAKE_LABEL":  &s.AudioTakeLabel,
		"AUDIO_ROOMTONE":    &s.AudioRoomtone,
		"AUDIO_TRACKS":      &s.AudioTracks,
		"COPY_MODE":         &s.CopyMode,
		"SOURCE_RECHECK":    &s.SourceRecheck,
		"KEEP_FILE_INFO":    &s.KeepFileInfo,
		"HASH_ALGO":         &s.HashAlgo,
		"CHECKSUM_FILE":     &s.ChecksumFile,
		"AUTO_EJECT":        &s.AutoEject,
		"WATCH_ON_START":    &s.WatchOnStart,
		"TERMINAL_ALERTS":   &s.TerminalAlerts,
		"REPORT_FORMAT":     &s.ReportFormat,
		"REPORT_PATH":       &s.ReportPath,
	}
}

// The yes/no settings stay "yes" and "no" in the settings file; the rest of the program
// asks these instead, so it works with true and false and a misspelled "yes" cannot creep
// in. Check has already made sure each one is exactly "yes" or "no".

// ShouldRenameCard: RENAME_CARD, rename a camera card's drive to its camera id.
func (s Settings) ShouldRenameCard() bool { return s.RenameCard == "yes" }

// ShouldLookForAudio: AUDIO_ENABLED, recognise audio cards.
func (s Settings) ShouldLookForAudio() bool { return s.AudioEnabled == "yes" }

// ShouldRenameAudio: AUDIO_RENAME, rename audio files on the copies.
func (s Settings) ShouldRenameAudio() bool { return s.AudioRename == "yes" }

// ShouldRecheckSource: SOURCE_RECHECK, read the card a second time in parallel mode.
func (s Settings) ShouldRecheckSource() bool { return s.SourceRecheck == "yes" }

// ShouldKeepFileInfo: KEEP_FILE_INFO, copy creation dates and Finder information.
func (s Settings) ShouldKeepFileInfo() bool { return s.KeepFileInfo == "yes" }

// ShouldAutoEject: AUTO_EJECT, eject a card once every copy is verified.
func (s Settings) ShouldAutoEject() bool { return s.AutoEject == "yes" }

// ShouldWatchOnStart: WATCH_ON_START, show the progress bars right after start.
func (s Settings) ShouldWatchOnStart() bool { return s.WatchOnStart == "yes" }

// Names lists every setting name, as written in the settings file.
func Names() []string {
	var s Settings
	var out []string
	for name := range s.fields() {
		out = append(out, name)
	}
	return out
}

// ErrNoFile means there is no settings file yet.
var ErrNoFile = errors.New("no settings file yet. Run: dit-offloader init")

// Load reads and checks the settings file at path.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{}, ErrNoFile
	}
	if err != nil {
		return Settings{}, fmt.Errorf("could not read %s: %w", path, err)
	}
	s, err := Parse(string(data), osEnv)
	if err != nil {
		return Settings{}, fmt.Errorf("%s, %w", path, err)
	}
	return s, nil
}

// Parse reads and checks settings-file text, starting from the defaults. env looks up
// environment variables for $NAME in double quotes.
func Parse(text string, env func(string) string) (Settings, error) {
	s := Defaults()
	as, err := parse(text, env)
	if err != nil {
		return Settings{}, err
	}
	fields := s.fields()
	for _, a := range as {
		f, ok := fields[a.name]
		if !ok {
			return Settings{}, &ParseError{a.line, fmt.Sprintf("%s is not a dit-offloader setting (see: dit-offloader init --print)", a.name)}
		}
		switch p := f.(type) {
		case *[]string:
			if !a.isList {
				// NAME="x" for a list setting: a list of one, as bash would treat it.
				*p = []string{a.values[0]}
			} else {
				*p = append([]string{}, a.values...) // () is an empty list, not "unset"
			}
		case *string:
			if a.isList {
				return Settings{}, &ParseError{a.line, fmt.Sprintf("%s takes a single value, not a list in ( )", a.name)}
			}
			*p = a.values[0]
		case *int:
			if a.isList {
				return Settings{}, &ParseError{a.line, fmt.Sprintf("%s takes a number, not a list in ( )", a.name)}
			}
			n, err := strconv.Atoi(a.values[0])
			if err != nil {
				return Settings{}, &ParseError{a.line, fmt.Sprintf("%s must be a whole number", a.name)}
			}
			*p = n
		}
	}
	if err := s.Check(); err != nil {
		return Settings{}, err
	}
	return s, nil
}

func hasWord(words []string, w string) bool { return oneOf(w, words...) }

func oneOf(value string, allowed ...string) bool {
	for _, a := range allowed {
		if value == a {
			return true
		}
	}
	return false
}

var (
	hhmmRE  = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`) // 00:00 to 23:59
	digitRE = regexp.MustCompile(`^[0-9]+$`)
)

// Check tests every value, with the same rules and messages as the bash version. A few
// things the bash version did not check are checked here too: the yes/no settings,
// MIN_DESTINATIONS, and "none" written together with other words in TERMINAL_ALERTS or
// REPORT_FORMAT.
func (s Settings) Check() error {
	type rule struct {
		ok  bool
		msg string
	}
	rules := []rule{
		{s.MinDestinations >= 1, "MIN_DESTINATIONS must be 1 or more"},
		{oneOf(s.VideoMode, "full", "clips"), "VIDEO_MODE must be full or clips"},
		{oneOf(s.CamSource, "filename", "volume"), "CAM_SOURCE must be filename or volume"},
		{oneOf(s.HashAlgo, "md5", "sha1", "sha256", "xxh64", "xxh128"), "HASH_ALGO must be md5, sha1, sha256, xxh64 or xxh128"},
		{oneOf(s.AudioRoomtone, "none", "ask", "last", "first", "shortest") || digitRE.MatchString(s.AudioRoomtone),
			"AUDIO_ROOMTONE must be none, ask, last, first, shortest or a take number"},
		{oneOf(s.ShootDay, "today", "cutoff", "clips", "ask"), "SHOOT_DAY must be today, cutoff, clips or ask"},
		{hhmmRE.MatchString(s.DayStartsAt), `DAY_STARTS_AT must be a time as HH:MM, e.g. "05:00"`},
		{oneOf(s.DayCheck, "warn", "stop", "off"), "DAY_CHECK must be warn, stop or off"},
		{oneOf(s.AudioTakes, "day", "all", "ask"), "AUDIO_TAKES must be day, all or ask"},
		{oneOf(s.SourceRecheck, "yes", "no"), "SOURCE_RECHECK must be yes or no"},
		{oneOf(s.KeepFileInfo, "yes", "no"), "KEEP_FILE_INFO must be yes or no"},
		{oneOf(s.CopyMode, "staged", "parallel"), "COPY_MODE must be staged or parallel"},
		{oneOf(s.WatchOnStart, "yes", "no"), "WATCH_ON_START must be yes or no"},
		{oneOf(s.RenameCard, "yes", "no"), "RENAME_CARD must be yes or no"},
		{oneOf(s.AudioEnabled, "yes", "no"), "AUDIO_ENABLED must be yes or no"},
		{oneOf(s.AudioRename, "yes", "no"), "AUDIO_RENAME must be yes or no"},
		{oneOf(s.AutoEject, "yes", "no"), "AUTO_EJECT must be yes or no"},
	}
	alerts := strings.Fields(s.TerminalAlerts)
	for _, w := range alerts {
		rules = append(rules, rule{oneOf(w, "bell", "title", "summary", "none"),
			"TERMINAL_ALERTS takes bell, title, summary (any of them, separated by spaces) or none"})
	}
	rules = append(rules, rule{!(len(alerts) > 1 && hasWord(alerts, "none")),
		`TERMINAL_ALERTS cannot have "none" together with other alerts`})
	formats := strings.Fields(s.ReportFormat)
	for _, w := range formats {
		rules = append(rules, rule{oneOf(w, "text", "html", "none"),
			"REPORT_FORMAT takes text, html (one or both, separated by a space) or none"})
	}
	rules = append(rules, rule{!(len(formats) > 1 && hasWord(formats, "none")),
		`REPORT_FORMAT cannot have "none" together with a format`})
	switch s.ChecksumFile {
	case "list", "none":
	case "mhl":
		rules = append(rules, rule{oneOf(s.HashAlgo, "md5", "sha1", "xxh64"),
			"CHECKSUM_FILE=mhl (classic MHL) only supports HASH_ALGO md5, sha1 or xxh64. For " + s.HashAlgo + " use CHECKSUM_FILE=ascmhl"})
	case "ascmhl":
		rules = append(rules, rule{oneOf(s.HashAlgo, "md5", "sha1", "xxh64", "xxh128"),
			"CHECKSUM_FILE=ascmhl supports HASH_ALGO md5, sha1, xxh64 or xxh128, not " + s.HashAlgo})
	default:
		rules = append(rules, rule{false, "CHECKSUM_FILE must be list, mhl, ascmhl or none"})
	}
	for _, r := range rules {
		if !r.ok {
			return errors.New(r.msg)
		}
	}
	return nil
}

//go:embed template.txt
var template string

// Template is the settings file "dit-offloader init" writes: every setting with the
// values it accepts and its default.
func Template() string { return template }
