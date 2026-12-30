// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/launcher/system"
	"github.com/nerv-base/Oddward/internal/launchsettings"
	"github.com/nerv-base/Oddward/internal/netcfg"
	"github.com/nerv-base/Oddward/internal/selfupdate"
)

func TestLinuxReleaseUsesSignedChecksAndLocalNotes(t *testing.T) {
	version, release := buildinfo.Version, linuxRelease
	t.Cleanup(func() { buildinfo.Version, linuxRelease = version, release })
	buildinfo.Version, linuxRelease = "1.2.3", ""
	root := t.TempDir()
	exe := filepath.Join(root, "bin", "oddward")
	if _, _, err := updateIdentity(exe, buildinfo.Version, buildinfo.UpdatePublicKey); !errors.Is(err, selfupdate.ErrDevelopmentBuild) {
		t.Fatalf("CI build: %v", err)
	}
	linuxRelease = "1"
	if _, _, err := updateIdentity(exe, buildinfo.Version, ""); !errors.Is(err, errNoUpdateKey) {
		t.Fatalf("missing key: %v", err)
	}
	s := launcher.NewShell(state.InitialNormal())
	defer s.Dispose()
	selfUpdate(s, exe, root, nil, netcfg.New(netcfg.Default(), nil), nil, launchsettings.Settings{})
	if !s.Model.Update.External || s.Model.Update.Phase != state.SelfUpdateIdle || s.Shown != nil {
		t.Fatalf("unexpected update mode: %+v", s.Model.Update)
	}
	ctx := context.Background()
	if !errors.Is(s.UpdateBackend.Stage(ctx, nil), selfupdate.ErrNotInstalled) || !errors.Is(s.UpdateBackend.Restart(), selfupdate.ErrNotInstalled) {
		t.Fatal("Windows installation enabled")
	}
	dir := filepath.Join(root, "share", "doc", "oddward")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "release-notes.md"), []byte("当前公告"), 0644); err != nil {
		t.Fatal(err)
	}
	notes := s.UpdateNotesBackend.(*system.SystemUpdateNotes)
	notes.Client.HTTP = nil
	for target, want := range map[string]string{"1.2.3": "当前公告", "1.3.0": "新版摘要"} {
		got, err := notes.FetchNotes(ctx, launcher.UpdateNotesQuery{To: target, Fallback: "新版摘要"})
		if err != nil || got.Markdown != want {
			t.Fatalf("%s: %+v %v", target, got, err)
		}
	}
}
