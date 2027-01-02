// SPDX-License-Identifier: GPL-3.0-or-later
//go:build linux

// Package desktopentry installs Oddward's managed user-level desktop entry and
// icon so XDG panels can resolve the game window's synthetic app_id.
package desktopentry

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nerv-base/Oddward/internal/cnlogin/gameicon"
	"github.com/nerv-base/Oddward/internal/cnlogin/gameid"
)

// ErrNoDataHome reports that neither XDG_DATA_HOME nor HOME provides a usable
// user data directory.
var ErrNoDataHome = errors.New("desktopentry: no user data directory")

// DataDir returns the user XDG data directory: an absolute XDG_DATA_HOME, else
// $HOME/.local/share.
func DataDir() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(xdg) {
		return filepath.Clean(xdg), nil
	}
	home := os.Getenv("HOME")
	if home == "" || !filepath.IsAbs(home) {
		return "", ErrNoDataHome
	}
	return filepath.Join(filepath.Clean(home), ".local", "share"), nil
}

func desktopEntry() string {
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Version=1.0\n" +
		"Name=异环\n" +
		"Name[en]=Neverness to Everness\n" +
		"Comment=Oddward managed entry for the Linux game window icon\n" +
		"Icon=" + gameid.IconName + "\n" +
		"Exec=oddward\n" +
		"Terminal=false\n" +
		"Categories=Game;\n" +
		"StartupWMClass=" + gameid.WindowAppID + "\n"
}

func iconSize(icon gameicon.Icon) int {
	if icon.Width > 0 && icon.Width == icon.Height {
		return icon.Width
	}
	return 256
}

// Install atomically writes the managed desktop entry and game icon. It only
// touches the Oddward-named files and is idempotent when the content matches.
func Install(icon gameicon.Icon) error {
	if len(icon.PNG) == 0 {
		return errors.New("desktopentry: empty icon PNG")
	}
	dataDir, err := DataDir()
	if err != nil {
		return err
	}
	desktopPath := filepath.Join(dataDir, "applications", gameid.DesktopFile)
	size := iconSize(icon)
	iconPath := filepath.Join(dataDir, "icons", "hicolor",
		fmt.Sprintf("%dx%d", size, size), "apps", gameid.IconName+".png")
	if err := writeFileAtomic(iconPath, icon.PNG); err != nil {
		return err
	}
	return writeFileAtomic(desktopPath, []byte(desktopEntry()))
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		if info, statErr := os.Stat(path); statErr == nil && info.Mode().Perm() == 0o644 {
			return nil
		}
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}
