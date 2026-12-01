package config

import (
	"os"
	"path/filepath"
	"runtime"
)

// The same places as the bash version on macOS and Linux, so existing settings and logs
// are found. Windows uses its usual folders for settings (Roaming) and for data kept on
// this computer (Local).

// FilePath is where the settings file is: $DIT_OFFLOADER_CONFIG if set, otherwise
// ~/.config/dit-offloader/config (or under $XDG_CONFIG_HOME), and on Windows
// %APPDATA%\dit-offloader\config.
func FilePath() string {
	if p := os.Getenv("DIT_OFFLOADER_CONFIG"); p != "" {
		return p
	}
	return filepath.Join(baseDir("XDG_CONFIG_HOME", ".config", "APPDATA"), "dit-offloader", "config")
}

// StatePath is where logs and offload records are kept: $DIT_OFFLOADER_STATE if set,
// otherwise ~/.local/state/dit-offloader (or under $XDG_STATE_HOME), and on Windows
// %LOCALAPPDATA%\dit-offloader.
func StatePath() string {
	if p := os.Getenv("DIT_OFFLOADER_STATE"); p != "" {
		return p
	}
	return filepath.Join(baseDir("XDG_STATE_HOME", filepath.Join(".local", "state"), "LOCALAPPDATA"), "dit-offloader")
}

func baseDir(xdgVar, homeSub, windowsVar string) string {
	if runtime.GOOS == "windows" {
		if d := os.Getenv(windowsVar); d != "" {
			return d
		}
	} else if d := os.Getenv(xdgVar); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, homeSub)
}
