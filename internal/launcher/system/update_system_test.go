// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows || linux

package system

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/launchsettings"
)

func TestSystemUpdateNotesPrefsRoundTripInAppMeta(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(ctx, database.Options{Path: filepath.Join(dir, "oddward.db"), NoBackup: true})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	notes := &SystemUpdateNotes{DB: db}
	prefs := notes.LoadPrefs(ctx)
	if !prefs.ShowNotesAfterUpdate || prefs.LastSeenVersion != "" || prefs.HasExistingProfile {
		t.Fatalf("initial prefs: %+v", prefs)
	}

	if err := notes.SaveLastSeenVersion(ctx, "0.4.0"); err != nil {
		t.Fatal(err)
	}
	if err := notes.SaveShowNotesAfterUpdate(ctx, false); err != nil {
		t.Fatal(err)
	}
	store, err := launchsettings.NewStore(db, filepath.Join(dir, "launcher-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, launchsettings.Settings{Downloads: launchsettings.DefaultDownloads(), UI: launchsettings.DefaultUI()}); err != nil {
		t.Fatal(err)
	}

	prefs = notes.LoadPrefs(ctx)
	if prefs.ShowNotesAfterUpdate || prefs.LastSeenVersion != "0.4.0" || !prefs.HasExistingProfile {
		t.Fatalf("reloaded prefs: %+v", prefs)
	}
}
