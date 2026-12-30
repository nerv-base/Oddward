// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows || linux

package system

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"

	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launchsettings"
	"github.com/nerv-base/Oddward/internal/selfupdate"
)

// SystemUpdater adapts selfupdate to the launcher. Stage works on the
// manifest the latest successful Check verified, never on UI-supplied data.
type SystemUpdater struct {
	Updater *selfupdate.Updater
	Store   *launchsettings.Store

	mu       sync.Mutex
	manifest *selfupdate.Manifest
}

func (u *SystemUpdater) Check(ctx context.Context) (launcher.UpdateOffer, error) {
	m, newer, err := u.Updater.Check(ctx)
	if err != nil {
		return launcher.UpdateOffer{}, err
	}
	u.mu.Lock()
	u.manifest = &m
	u.mu.Unlock()
	return launcher.UpdateOffer{Version: m.Version, Notes: m.Notes, Published: m.Published, Size: m.Package.Size, Newer: newer}, nil
}

const (
	metaLastSeenVersion       = "update.last_seen_version"
	metaShowNotesAfterRestart = "update.show_notes_after_update"
)

// SystemUpdateNotes serves display-only Markdown release notes, allowlisted
// cover illustrations, and post-update reading preferences stored in app_meta.
type SystemUpdateNotes struct {
	Client       *selfupdate.NotesClient
	DB           *database.DB
	LocalDir     string
	LocalVersion string
}

// UpdateNotesPrefs holds the persisted post-update changelog preferences.
type UpdateNotesPrefs struct {
	LastSeenVersion      string
	ShowNotesAfterUpdate bool
	HasExistingProfile   bool
}

func (u *SystemUpdateNotes) LoadPrefs(ctx context.Context) UpdateNotesPrefs {
	prefs := UpdateNotesPrefs{ShowNotesAfterUpdate: true}
	if u == nil || u.DB == nil {
		return prefs
	}
	var val string
	if err := u.DB.QueryRow(ctx, "SELECT value FROM app_meta WHERE key = ?", metaLastSeenVersion).Scan(&val); err == nil {
		prefs.LastSeenVersion = strings.TrimSpace(val)
	}
	val = ""
	if err := u.DB.QueryRow(ctx, "SELECT value FROM app_meta WHERE key = ?", metaShowNotesAfterRestart).Scan(&val); err == nil {
		prefs.ShowNotesAfterUpdate = strings.TrimSpace(val) != "0"
	}
	var exists int
	if err := u.DB.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM launch_settings)").Scan(&exists); err == nil {
		prefs.HasExistingProfile = exists == 1
	}
	return prefs
}

func (u *SystemUpdateNotes) FetchNotes(ctx context.Context, q launcher.UpdateNotesQuery) (launcher.UpdateNotesResult, error) {
	if u == nil || u.Client == nil {
		return launcher.UpdateNotesResult{}, errors.New("更新公告服务未初始化")
	}
	// 新版公告获取失败时只回退到该版本的签名摘要，避免展示旧版随包公告。
	localDir := u.LocalDir
	if q.To != "" && q.To != u.LocalVersion {
		localDir = ""
	}
	res, err := u.Client.FetchNotes(ctx, selfupdate.NotesQuery{
		FromVersion:    q.From,
		ToVersion:      q.To,
		IncludeHistory: q.IncludeHistory,
		FallbackNotes:  q.Fallback,
		LocalDir:       localDir,
	})
	if err != nil {
		return launcher.UpdateNotesResult{}, err
	}
	return launcher.UpdateNotesResult{
		Markdown: res.Markdown,
		Source:   res.Source,
		Versions: res.Versions,
	}, nil
}

func (u *SystemUpdateNotes) FetchImage(ctx context.Context, rawURL string) ([]byte, error) {
	if u == nil || u.Client == nil {
		return nil, errors.New("更新公告图片服务未初始化")
	}
	return u.Client.FetchImage(ctx, rawURL)
}

func (u *SystemUpdateNotes) SaveLastSeenVersion(ctx context.Context, version string) error {
	if u == nil || u.DB == nil {
		return nil
	}
	version = strings.TrimSpace(version)
	return u.DB.Tx(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			"INSERT INTO app_meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
			metaLastSeenVersion, version)
		return err
	})
}

func (u *SystemUpdateNotes) SaveShowNotesAfterUpdate(ctx context.Context, enabled bool) error {
	if u == nil || u.DB == nil {
		return nil
	}
	val := "0"
	if enabled {
		val = "1"
	}
	return u.DB.Tx(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			"INSERT INTO app_meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
			metaShowNotesAfterRestart, val)
		return err
	})
}

func (u *SystemUpdater) Stage(ctx context.Context, progress func(done, total int64)) error {
	if u.Updater.Layout.Root == "" {
		return selfupdate.ErrNotInstalled
	}
	u.mu.Lock()
	m := u.manifest
	u.mu.Unlock()
	if m == nil {
		return errors.New("尚未检查到可用的更新")
	}
	_, err := u.Updater.Stage(ctx, *m, progress)
	return err
}

func (u *SystemUpdater) Restart() error {
	if u.Updater.Layout.Root == "" {
		return selfupdate.ErrNotInstalled
	}
	return u.Updater.Layout.Restart()
}

func (u *SystemUpdater) SaveSkipped(ctx context.Context, version string) error {
	if u.Store == nil {
		return nil
	}
	return u.Store.Update(ctx, func(s *launchsettings.Settings) { s.SkippedVersion = version })
}
