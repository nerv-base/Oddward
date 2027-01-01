// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows || linux

package main

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"runtime"
	"time"

	"github.com/nerv-base/Oddward/internal/buildinfo"
	"github.com/nerv-base/Oddward/internal/database"
	"github.com/nerv-base/Oddward/internal/launcher"
	"github.com/nerv-base/Oddward/internal/launcher/state"
	"github.com/nerv-base/Oddward/internal/launcher/system"
	"github.com/nerv-base/Oddward/internal/launchsettings"
	"github.com/nerv-base/Oddward/internal/netcfg"
	"github.com/nerv-base/Oddward/internal/selfupdate"
)

// 仅由 Linux 发行构建注入，带测试版本号的 CI 包也保持关闭。
var linuxRelease string

// 两个平台共用签名检查、公告和阅读偏好。只有 Windows 安装版会切换版本目录。
func selfUpdate(s *launcher.Shell, executable, cacheRoot string, db *database.DB, network *netcfg.Network, store *launchsettings.Store, saved launchsettings.Settings) {
	u := &s.Model.Update
	u.Current, u.Skipped = buildinfo.Version, saved.SkippedVersion
	if curV, cerr := selfupdate.ParseVersion(u.Current); cerr == nil && u.Skipped != "" {
		if skipV, serr := selfupdate.ParseVersion(u.Skipped); serr == nil && curV.Compare(skipV) >= 0 {
			u.Skipped = ""
		}
	}

	layout, key, err := updateIdentity(executable, buildinfo.Version, buildinfo.UpdatePublicKey)
	localDir := layout.Dir
	if runtime.GOOS == "linux" && filepath.IsAbs(executable) {
		localDir = filepath.Join(filepath.Dir(executable), "..", "share", "doc", "oddward")
	}
	ua := "Oddward"
	if buildinfo.Version != "" {
		ua = "Oddward/" + buildinfo.Version
	}
	notesBackend := &system.SystemUpdateNotes{
		Client: &selfupdate.NotesClient{
			HTTP:       network.Client(0),
			Repository: buildinfo.Repository,
			UserAgent:  ua,
			CacheDir:   filepath.Join(cacheRoot, "cache", "release-notes"),
		},
		DB:           db,
		LocalDir:     localDir,
		LocalVersion: buildinfo.Version,
	}
	s.UpdateNotesBackend = notesBackend

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	prefs := notesBackend.LoadPrefs(ctx)
	cancel()
	s.Model, _ = state.Reduce(s.Model, state.Event{
		Kind:    state.UpdatePrefsLoaded,
		Message: prefs.LastSeenVersion,
		Enabled: prefs.ShowNotesAfterUpdate,
	})

	if err != nil {
		u.Phase, u.Note = state.SelfUpdateUnsupported, err.Error()
		return
	}

	if curV, perr := selfupdate.ParseVersion(buildinfo.Version); perr == nil {
		if prefs.LastSeenVersion != "" {
			if prevV, verr := selfupdate.ParseVersion(prefs.LastSeenVersion); verr == nil && curV.Compare(prevV) > 0 {
				if prefs.ShowNotesAfterUpdate {
					s.PostUpdatePromptPending = true
					s.PostUpdatePromptFrom = prefs.LastSeenVersion
				} else {
					go notesBackend.SaveLastSeenVersion(context.Background(), buildinfo.Version)
				}
			}
		} else if prefs.HasExistingProfile && prefs.ShowNotesAfterUpdate {
			// 兼容尚未记录已读版本的旧档案。
			s.PostUpdatePromptPending = true
			s.PostUpdatePromptFrom = ""
		} else {
			go notesBackend.SaveLastSeenVersion(context.Background(), buildinfo.Version)
		}
	}

	u.Phase = state.SelfUpdateIdle
	s.UpdateBackend = &system.SystemUpdater{
		Updater: &selfupdate.Updater{HTTP: network.Client(0), Repository: buildinfo.Repository, PublicKey: key, Layout: layout},
		Store:   store,
	}
	if runtime.GOOS == "linux" {
		u.External = true
		return
	}
	s.Shown = func() {
		// Reaching the first frame proves this version starts; only then is
		// it trusted and are older versions cleaned up.
		if err := selfupdate.MarkHealthy(layout.Dir); err != nil {
			log.Printf("could not mark version healthy: %v", err)
			return
		}
		// 先让启动桩确认首帧，再结束数据库兼容期。中途退出时下次启动可以重试。
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := db.ConfirmSchema(ctx); err != nil {
			log.Printf("could not confirm database schema: %v", err)
			return
		}
		if err := selfupdate.Prune(layout.Root, layout.Dir); err != nil {
			log.Printf("could not remove old versions: %v", err)
		}
	}
}

var errNoUpdateKey = errors.New("此构建未配置更新签名，不检查更新")

func updateIdentity(executable, version, publicKey string) (selfupdate.Layout, []byte, error) {
	if version == "" {
		return selfupdate.Layout{}, nil, selfupdate.ErrDevelopmentBuild
	}
	key, err := selfupdate.ParsePublicKey(publicKey)
	if err != nil {
		return selfupdate.Layout{}, nil, err
	}
	if key == nil {
		return selfupdate.Layout{}, nil, errNoUpdateKey
	}
	if runtime.GOOS == "linux" {
		if linuxRelease != "1" {
			return selfupdate.Layout{}, nil, selfupdate.ErrDevelopmentBuild
		}
		v, err := selfupdate.ParseVersion(version)
		return selfupdate.Layout{Version: v}, key, err
	}
	layout, err := selfupdate.Discover(executable, version)
	if err != nil {
		return selfupdate.Layout{}, nil, selfupdate.ErrNotInstalled
	}
	return layout, key, nil
}
