// SPDX-License-Identifier: GPL-3.0-or-later
//go:build linux

package desktopentry

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nerv-base/Oddward/internal/cnlogin/gameicon"
	"github.com/nerv-base/Oddward/internal/cnlogin/gameid"
)

func testIcon(t *testing.T, size int) gameicon.Icon {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return gameicon.Icon{PNG: buf.Bytes(), Width: size, Height: size}
}

func TestInstallWritesDesktopEntryAndIcon(t *testing.T) {
	data := filepath.Join(t.TempDir(), "xdg data")
	home := filepath.Join(t.TempDir(), "home")
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("HOME", home)
	icon := testIcon(t, 256)
	if err := Install(icon); err != nil {
		t.Fatal(err)
	}
	desktopPath := filepath.Join(data, "applications", gameid.DesktopFile)
	info, err := os.Stat(desktopPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("desktop permissions = %o, want 0644", info.Mode().Perm())
	}
	desktop, err := os.ReadFile(desktopPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"[Desktop Entry]\n",
		"Type=Application\n",
		"Name=异环\n",
		"Icon=" + gameid.IconName + "\n",
		"StartupWMClass=" + gameid.WindowAppID + "\n",
		"Categories=Game;\n",
		"Terminal=false\n",
		"Exec=oddward\n",
	} {
		if !strings.Contains(string(desktop), want) {
			t.Errorf("desktop entry missing %q:\n%s", want, desktop)
		}
	}
	if strings.Contains(string(desktop), "NoDisplay=true") {
		t.Errorf("desktop entry must stay visible for the Noctalia app cache:\n%s", desktop)
	}
	iconPath := filepath.Join(data, "icons", "hicolor", "256x256", "apps", gameid.IconName+".png")
	gotIcon, err := os.ReadFile(iconPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotIcon, icon.PNG) {
		t.Fatal("installed icon does not match extracted PNG")
	}
	iconInfo, err := os.Stat(iconPath)
	if err != nil {
		t.Fatal(err)
	}
	if iconInfo.Mode().Perm() != 0o644 {
		t.Fatalf("icon permissions = %o, want 0644", iconInfo.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(home, ".local")); !os.IsNotExist(err) {
		t.Fatalf("HOME fallback was used despite absolute XDG_DATA_HOME: %v", err)
	}
}

func TestInstallFallsBackToHomeWhenXDGIsNotAbsolute(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	t.Setenv("XDG_DATA_HOME", "relative/xdg")
	t.Setenv("HOME", home)
	if err := Install(testIcon(t, 128)); err != nil {
		t.Fatal(err)
	}
	iconPath := filepath.Join(home, ".local", "share", "icons", "hicolor", "128x128", "apps", gameid.IconName+".png")
	if _, err := os.Stat(iconPath); err != nil {
		t.Fatalf("icon not written under HOME fallback: %v", err)
	}
	desktopPath := filepath.Join(home, ".local", "share", "applications", gameid.DesktopFile)
	if _, err := os.Stat(desktopPath); err != nil {
		t.Fatalf("desktop entry not written under HOME fallback: %v", err)
	}
}

func TestInstallFailsWithoutHomeOrAbsoluteXDG(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "")
	if err := Install(testIcon(t, 256)); err == nil {
		t.Fatal("Install succeeded without a data directory")
	}
}

func TestInstallIsIdempotentAndLeavesUnrelatedFilesAlone(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	unrelated := filepath.Join(data, "applications", "other-app.desktop")
	if err := os.MkdirAll(filepath.Dir(unrelated), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unrelated, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	icon := testIcon(t, 256)
	if err := Install(icon); err != nil {
		t.Fatal(err)
	}
	desktopPath := filepath.Join(data, "applications", gameid.DesktopFile)
	firstDesktop, err := os.ReadFile(desktopPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := Install(icon); err != nil {
		t.Fatal(err)
	}
	secondDesktop, err := os.ReadFile(desktopPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstDesktop, secondDesktop) {
		t.Fatal("second Install changed desktop entry")
	}
	if got, err := os.ReadFile(unrelated); err != nil || string(got) != "keep me" {
		t.Fatalf("unrelated desktop entry was modified: %q, %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Join(data, "applications"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}
