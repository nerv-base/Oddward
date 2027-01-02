// SPDX-License-Identifier: GPL-3.0-or-later
//go:build linux

package session

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nerv-base/Oddward/internal/cnlogin/accounts"
	"github.com/nerv-base/Oddward/internal/cnlogin/broker"
	"github.com/nerv-base/Oddward/internal/cnlogin/gameicon"
	"github.com/nerv-base/Oddward/internal/cnlogin/gameid"
	"github.com/nerv-base/Oddward/internal/cnlogin/helperipc"
	"github.com/nerv-base/Oddward/internal/cnlogin/launch"
	"github.com/nerv-base/Oddward/internal/cnlogin/runner"
)

func sessionTestIcon(t *testing.T, size int) gameicon.Icon {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return gameicon.Icon{PNG: buf.Bytes(), Width: size, Height: size}
}

func TestPlanStartInstallsDesktopIntegrationBeforeHelper(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	dataHome := filepath.Join(t.TempDir(), "xdg-data")
	t.Setenv("XDG_DATA_HOME", dataHome)
	oldListen, oldStart, oldBroker := listenLinuxHelper, startLinuxHelper, startLinuxBroker
	oldExtract := extractLinuxGameIcon
	t.Cleanup(func() {
		listenLinuxHelper, startLinuxHelper, startLinuxBroker = oldListen, oldStart, oldBroker
		extractLinuxGameIcon = oldExtract
	})
	icon := sessionTestIcon(t, 256)
	var gotPaths []string
	extractLinuxGameIcon = func(paths []string) (gameicon.Icon, error) {
		gotPaths = append([]string(nil), paths...)
		return icon, nil
	}
	desktopPath := filepath.Join(dataHome, "applications", gameid.DesktopFile)
	iconPath := filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps", gameid.IconName+".png")
	brokerSentinels := []error{errors.New("first start stopped"), errors.New("second start stopped")}
	var desktopBeforeHelper [2]bool
	var iconBeforeHelper [2]bool
	attempt := -1
	startLinuxHelper = func(context.Context, runner.Proton, string, []string) (linuxHelperProcess, error) {
		_, err := os.Stat(desktopPath)
		desktopBeforeHelper[attempt] = err == nil
		_, err = os.Stat(iconPath)
		iconBeforeHelper[attempt] = err == nil
		return &fakeLinuxProcess{}, nil
	}
	startLinuxBroker = func(context.Context, io.ReadWriteCloser, string) (*broker.Client, error) {
		return nil, brokerSentinels[attempt]
	}
	for i := 0; i < 2; i++ {
		attempt = i
		listenLinuxHelper = func(helperipc.Options) (linuxHelperServer, error) {
			return &fakeLinuxHelperServer{env: []string{"X=1"}, conn: &fakeLinuxConn{}}, nil
		}
		plan, err := Prepare(context.Background(), Config{
			Root: root, Accounts: accounts.NewMemoryStore(),
			Proton: &ProtonConfig{Path: "/tmp/proton", CompatData: prefix, HelperPath: helper},
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = plan.Start(context.Background())
		_ = plan.Close()
		if !errors.Is(err, brokerSentinels[i]) {
			t.Fatalf("Start %d error = %v, want broker sentinel", i, err)
		}
		if !desktopBeforeHelper[i] || !iconBeforeHelper[i] {
			t.Fatalf("desktop integration not installed before helper start: desktop=%v icon=%v", desktopBeforeHelper[i], iconBeforeHelper[i])
		}
	}
	desktop, err := os.ReadFile(desktopPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(desktop), "StartupWMClass="+gameid.WindowAppID+"\n") {
		t.Fatalf("desktop entry missing StartupWMClass: %s", desktop)
	}
	gotIcon, err := os.ReadFile(iconPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotIcon, icon.PNG) {
		t.Fatal("installed icon does not match extracted PNG")
	}
	wantGame := filepath.Join(root, "fhd", "Client", "WindowsNoEditor", "HT", "Binaries", "Win64", "HTGame.exe")
	if len(gotPaths) == 0 || gotPaths[0] != wantGame {
		t.Fatalf("icon candidate paths = %q, want first %q", gotPaths, wantGame)
	}
}

func TestPlanStartContinuesWhenIconExtractionFails(t *testing.T) {
	prefix, root, helper := linuxSessionFixture(t)
	dataHome := filepath.Join(t.TempDir(), "xdg-data")
	t.Setenv("XDG_DATA_HOME", dataHome)
	oldListen, oldStart, oldBroker := listenLinuxHelper, startLinuxHelper, startLinuxBroker
	oldExtract := extractLinuxGameIcon
	t.Cleanup(func() {
		listenLinuxHelper, startLinuxHelper, startLinuxBroker = oldListen, oldStart, oldBroker
		extractLinuxGameIcon = oldExtract
	})
	extractLinuxGameIcon = func([]string) (gameicon.Icon, error) {
		return gameicon.Icon{}, errors.New("no icon resource")
	}
	helperStarted := false
	startLinuxHelper = func(context.Context, runner.Proton, string, []string) (linuxHelperProcess, error) {
		helperStarted = true
		return &fakeLinuxProcess{}, nil
	}
	sentinel := errors.New("broker stopped")
	listenLinuxHelper = func(helperipc.Options) (linuxHelperServer, error) {
		return &fakeLinuxHelperServer{env: []string{"X=1"}, conn: &fakeLinuxConn{}}, nil
	}
	startLinuxBroker = func(context.Context, io.ReadWriteCloser, string) (*broker.Client, error) {
		return nil, sentinel
	}
	plan, err := Prepare(context.Background(), Config{
		Root: root, Accounts: accounts.NewMemoryStore(),
		Proton: &ProtonConfig{Path: "/tmp/proton", CompatData: prefix, HelperPath: helper},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	if _, err := plan.Start(context.Background()); !errors.Is(err, sentinel) {
		t.Fatalf("Start error = %v, want broker sentinel", err)
	}
	if !helperStarted {
		t.Fatal("helper was not started after icon extraction failure")
	}
	if _, err := os.Stat(filepath.Join(dataHome, "applications", gameid.DesktopFile)); !os.IsNotExist(err) {
		t.Fatalf("desktop entry unexpectedly created without icon: %v", err)
	}
}

func TestLinuxIconCandidateOrder(t *testing.T) {
	root := t.TempDir()
	launcherDir := filepath.Join(root, "NTELauncher")
	paths := linuxIconCandidatePaths(launch.Info{
		GameExecutable:     filepath.Join(root, "HTGame.exe"),
		LauncherExecutable: filepath.Join(launcherDir, "NTEGame.exe"),
		LauncherDirectory:  launcherDir,
	})
	want := []string{
		filepath.Join(root, "HTGame.exe"),
		filepath.Join(launcherDir, "NTEGame.exe"),
		filepath.Join(launcherDir, "NTELauncher.exe"),
	}
	if strings.Join(paths, "\n") != strings.Join(want, "\n") {
		t.Fatalf("candidate paths = %q, want %q", paths, want)
	}
}
