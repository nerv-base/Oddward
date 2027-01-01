// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nerv-base/Oddward/internal/database/dbtest"
	"github.com/nerv-base/Oddward/internal/launchsettings"
)

func TestStartupSettingsAdoptBeforeUse(t *testing.T) {
	for _, rollback := range []bool{false, true} {
		db := dbtest.Open(t)
		path := filepath.Join(t.TempDir(), "launcher-v1.json")
		store, err := launchsettings.NewStore(db, path)
		if err != nil {
			t.Fatal(err)
		}
		if rollback {
			initial, err := loadStartupSettings(db, store)
			if err != nil || initial.UI != launchsettings.DefaultUI() {
				t.Fatalf("新档案默认设置异常 %v %v", initial, err)
			}
			if err := store.Save(t.Context(), initial); err != nil {
				t.Fatal(err)
			}
		}
		data := []byte(`{"version":6,"gameRoot":"","riskVersion":"","skippedVersion":"0.9.0",
			"network":{"proxy":"custom","proxyURL":"http://127.0.0.1:1","mirror":false,"mirrorPrefix":""},
			"downloads":{"rateLimitKiB":4096},"ui":{"closeToTray":false,"accentFollow":true,"checkUpdates":false}}`)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := loadStartupSettings(db, store)
		want := launchsettings.Settings{
			SkippedVersion: "0.9.0",
			Network:        launchsettings.Network{Proxy: "custom", ProxyURL: "http://127.0.0.1:1"},
			Downloads:      launchsettings.Downloads{RateLimitKiB: 4096},
			UI:             launchsettings.UI{AccentFollow: true},
		}
		if err != nil || got != want {
			t.Errorf("回滚=%t，启动时未应用镜像设置 %+v %v", rollback, got, err)
		}
		if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadStartupSettings(db, store); err == nil {
			t.Error("损坏的镜像应中止启动")
		}
	}
}

func TestStartupSettingsUnavailableGameDirectory(t *testing.T) {
	db := dbtest.Open(t)
	root := t.TempDir()
	store, err := launchsettings.NewStore(db, filepath.Join(root, "launcher-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := loadStartupSettings(db, store)
	if err != nil {
		t.Fatal(err)
	}
	saved.GameRoot = filepath.Join(root, "game")
	if err := store.Save(t.Context(), saved); err != nil {
		t.Fatal(err)
	}
	// 仅模拟上次保存的目录失效，旧版镜像的摘要仍与库中一致。
	if err := os.WriteFile(saved.GameRoot, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := loadStartupSettings(db, store); err != nil || got.GameRoot != "" {
		t.Fatalf("设置已导入但目录失效时仍应可启动 %v %v", got, err)
	}
}
